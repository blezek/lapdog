package store

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"math"
)

// SyncLap identifies a timed, non-pit lap with no recorded incidents.
type SyncLap struct {
	Weather *Weather `json:"weather,omitempty"`
	Number  int      `json:"number"`
	Seconds float64  `json:"seconds"`
}

// SyncResult is the session summary shared with LapDog Server.
type SyncResult struct {
	Weather        *Weather `json:"weather,omitempty"`
	UUID           string   `json:"id"`
	SessionType    string   `json:"sessionType"`
	EventContext   string   `json:"eventContext"`
	Car            *string  `json:"car"`
	Track          *string  `json:"track"`
	StartedAt      string   `json:"startedAt"`
	EndedAt        string   `json:"endedAt"`
	DrivingSeconds float64  `json:"drivingSeconds"`
	Laps           int      `json:"laps"`
	Incidents      int      `json:"incidents"`

	SubsessionID        *int    `json:"subsessionId,omitempty"`
	SessionNumber       *int    `json:"sessionNumber,omitempty"`
	CarID               *int    `json:"carId,omitempty"`
	TrackID             *int    `json:"trackId,omitempty"`
	TrackConfig         *string `json:"trackConfig,omitempty"`
	StartingPosition    *int    `json:"startingPosition,omitempty"`
	FinishPosition      *int    `json:"finishPosition,omitempty"`
	FinishClassPosition *int    `json:"finishClassPosition,omitempty"`
	FieldSize           *int    `json:"fieldSize,omitempty"`

	// ResultsOfficial records an affirmative flag from this race's iRacing YAML.
	ResultsOfficial *bool    `json:"resultsOfficial,omitempty"`
	FastestCleanLap *SyncLap `json:"fastestCleanLap,omitempty"`
}

// SyncResults returns all completed sessions for the verified driver.
func (s *Store) SyncResults(ctx context.Context, driverID int) ([]SyncResult, error) {
	rows, err := s.reader.QueryContext(ctx, `
SELECT s.uuid, s.session_type, s.event_context, s.car_name, s.track_name, s.started_at, s.ended_at,
       s.driving_seconds, s.laps_completed, s.incidents,
       CASE WHEN s.subsession_id > 0 THEN s.subsession_id END,
       CASE WHEN s.session_num >= 0 THEN s.session_num END,
       CASE WHEN s.car_id > 0 THEN s.car_id END,
       CASE WHEN s.track_id > 0 THEN s.track_id END,
       NULLIF(TRIM(s.track_config), ''),
       CASE WHEN s.starting_position > 0 THEN s.starting_position END,
       CASE WHEN s.finish_position > 0 THEN s.finish_position END,
       CASE WHEN s.finish_class_position > 0 THEN s.finish_class_position END,
       CASE WHEN s.field_size > 0 THEN s.field_size END,
       CASE WHEN s.session_type = 'Race' AND EXISTS (
           SELECT 1 FROM json_each(
               CASE WHEN json_valid(s.classify_source_json) THEN s.classify_source_json ELSE '{}' END,
               '$.SessionInfo.Sessions'
           ) info
           WHERE CASE WHEN info.type = 'object' THEN info.value->>'SessionNum' END = s.session_num
             AND CASE WHEN info.type = 'object' THEN json_type(info.value, '$.ResultsOfficial') END = 'integer'
             AND CASE WHEN info.type = 'object' THEN info.value->>'ResultsOfficial' END > 0
       ) THEN 1 END,
       fastest.lap_number, fastest.lap_time_s, s.weather, fastest.weather
FROM sessions s
LEFT JOIN laps fastest ON fastest.id = (
    SELECT l.id FROM laps l
    WHERE l.session_id = s.id AND l.lap_number > 0 AND l.lap_time_s > 0
      AND l.incidents_on_lap = 0 AND l.is_pit_lap = 0
    ORDER BY l.lap_time_s, l.lap_number LIMIT 1
)
WHERE s.driver_user_id = ? AND s.ended_at IS NOT NULL
ORDER BY s.started_at DESC, s.id DESC`, driverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	results := []SyncResult{}
	for rows.Next() {
		var result SyncResult
		var lapWeather *Weather
		var lapNumber *int
		var lapTime *float64
		if err := rows.Scan(&result.UUID, &result.SessionType, &result.EventContext, &result.Car,
			&result.Track, &result.StartedAt, &result.EndedAt, &result.DrivingSeconds, &result.Laps, &result.Incidents,
			&result.SubsessionID, &result.SessionNumber, &result.CarID, &result.TrackID, &result.TrackConfig,
			&result.StartingPosition, &result.FinishPosition, &result.FinishClassPosition, &result.FieldSize,
			&result.ResultsOfficial, &lapNumber, &lapTime, &result.Weather, &lapWeather); err != nil {
			return nil, err
		}
		if lapNumber != nil && lapTime != nil && !math.IsInf(*lapTime, 0) {
			result.FastestCleanLap = &SyncLap{Number: *lapNumber, Seconds: *lapTime, Weather: lapWeather}
		}
		results = append(results, result)
	}
	return results, rows.Err()
}

// PendingResult keeps the digest of the exact snapshot sent over HTTP.
// The private digest is excluded from the flattened SyncResult JSON.
type PendingResult struct {
	SyncResult
	digest     [sha256.Size]byte
	generation string
}

// PendingSync filters by content, including corrections to old sessions.
func (s *Store) PendingSync(ctx context.Context, origin string, driverID int, generation string, force bool) ([]PendingResult, error) {
	results, err := s.SyncResults(ctx, driverID)
	if err != nil {
		return nil, err
	}
	known := make(map[string][]byte)
	if !force {
		// Ignore checkpoints from an earlier history. Each accepted batch replaces
		// its own rows so interrupted generation changes resume like normal uploads.
		rows, err := s.reader.QueryContext(ctx, `SELECT session_uuid,content_hash FROM sync_checkpoints
			WHERE server_origin=? AND driver_id=? AND generation=?`, origin, driverID, generation)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			var hash []byte
			if err := rows.Scan(&id, &hash); err != nil {
				return nil, err
			}
			known[id] = hash
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	var pending []PendingResult
	for _, result := range results {
		body, err := json.Marshal(result)
		if err != nil {
			return nil, err
		}
		hash := sha256.Sum256(body)
		if !bytes.Equal(known[result.UUID], hash[:]) {
			pending = append(pending, PendingResult{result, hash, generation})
		}
	}
	return pending, nil
}

// ResetSync makes a partially completed forced sync resumable as a normal sync.
func (s *Store) ResetSync(ctx context.Context, origin string, driverID int) error {
	_, err := s.writer.ExecContext(ctx, "DELETE FROM sync_checkpoints WHERE server_origin=? AND driver_id=?", origin, driverID)
	return err
}

func (s *Store) AcknowledgeSync(ctx context.Context, origin string, driverID int, batch []PendingResult) error {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO sync_checkpoints
 (server_origin,driver_id,session_uuid,content_hash,synced_at,generation) VALUES (?,?,?,?,?,?)
 ON CONFLICT(server_origin,driver_id,session_uuid) DO UPDATE SET
 content_hash=excluded.content_hash,synced_at=excluded.synced_at,generation=excluded.generation`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	now := Now()
	for _, r := range batch {
		if _, err := stmt.ExecContext(ctx, origin, driverID, r.UUID, r.digest[:], now, r.generation); err != nil {
			return err
		}
	}
	return tx.Commit()
}
