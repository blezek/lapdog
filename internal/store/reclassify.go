package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/blezek/lapdog/internal/capture"
	"github.com/blezek/lapdog/internal/classify"
	"github.com/blezek/lapdog/internal/sessionyaml"
)

// Reclassify replays stored provenance through the current classifier.
func (s *Store) Reclassify() (int, error) {
	return s.reclassify("")
}

// ReclassifyFromCaptures recovers Career Mode roster names from saved
// captures for sessions recorded before the field was retained in the database.
func (s *Store) ReclassifyFromCaptures(captureDir string) (int, error) {
	dir, err := os.Stat(captureDir)
	if err != nil {
		return 0, fmt.Errorf("store: open captures directory: %w", err)
	}
	if !dir.IsDir() {
		return 0, fmt.Errorf("store: %s is not a captures directory", captureDir)
	}
	return s.reclassify(captureDir)
}

func (s *Store) reclassify(captureDir string) (int, error) {
	rows, err := s.reader.Query(
		`SELECT id, session_num, session_type, event_context, ai_opponent_count,
		        COALESCE(ai_detection, ''), classify_source_json, COALESCE(capture_file, '')
		 FROM sessions ORDER BY id`)
	if err != nil {
		return 0, fmt.Errorf("store: read sessions for reclassify: %w", err)
	}
	defer rows.Close()

	type pending struct {
		id     int64
		result classify.Result
		source string
		roster string
	}
	var work []pending

	for rows.Next() {
		var (
			id           int64
			num          int
			st, ctx      string
			aiCount      int
			aiHow        string
			source, file string
		)
		if err := rows.Scan(&id, &num, &st, &ctx, &aiCount, &aiHow, &source, &file); err != nil {
			return 0, fmt.Errorf("store: scan session for reclassify: %w", err)
		}
		if source == "" || source == "{}" {
			continue
		}
		var info sessionyaml.Info
		if err := json.Unmarshal([]byte(source), &info); err != nil {
			continue
		}

		var roster string
		w := &info.WeekendInfo
		if captureDir != "" {
			// The capture pass updates only rows with recovered Career evidence.
			if w.SubSessionID != 0 || w.Official != 0 || w.LeagueID != 0 || w.AIRosterName != "" ||
				!filepath.IsLocal(file) || filepath.Base(file) != file || filepath.Ext(file) != capture.Ext {
				continue
			}
			roster, err = careerRosterFromCapture(filepath.Join(captureDir, file), num, w.TrackID)
			if err != nil {
				return 0, fmt.Errorf("store: recover roster for session %d from %s: %w", id, file, err)
			}
			if roster == "" {
				continue
			}
			w.AIRosterName = roster
		}

		res := classify.Classify(&info, num)
		if roster == "" && string(res.SessionType) == st &&
			string(res.EventContext) == ctx &&
			res.AIOpponentCount == aiCount &&
			string(res.AIDetection) == aiHow {
			continue
		}
		work = append(work, pending{id: id, result: res, source: source, roster: roster})
	}
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("store: iterate sessions for reclassify: %w", err)
	}
	rows.Close()

	if len(work) == 0 {
		return 0, nil
	}

	tx, err := s.writer.Begin()
	if err != nil {
		return 0, fmt.Errorf("store: begin reclassify: %w", err)
	}
	defer tx.Rollback()
	var updated int
	for _, p := range work {
		result, err := tx.Exec(
			`UPDATE sessions
			 SET session_type = ?, event_context = ?, ai_opponent_count = ?,
			     ai_detection = ?, updated_at = ?,
			     classify_source_json = CASE WHEN ? = '' THEN classify_source_json
			         ELSE json_set(classify_source_json, '$.WeekendInfo.AIRosterName', ?) END
			 WHERE id = ? AND classify_source_json = ?`,
			p.result.SessionType, p.result.EventContext, p.result.AIOpponentCount,
			p.result.AIDetection, Now(), p.roster, p.roster, p.id, p.source,
		)
		if err != nil {
			return 0, fmt.Errorf("store: reclassify session %d: %w", p.id, err)
		}
		n, err := result.RowsAffected()
		if err != nil {
			return 0, fmt.Errorf("store: count reclassified sessions: %w", err)
		}
		updated += int(n)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("store: commit reclassify: %w", err)
	}
	return updated, nil
}

func careerRosterFromCapture(path string, sessionNum, trackID int) (string, error) {
	r, err := capture.OpenReader(path)
	if errors.Is(err, os.ErrNotExist) {
		// Capture retention can remove files before their session rows.
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer r.Close()

	for {
		rec, err := r.Next()
		if errors.Is(err, io.EOF) {
			return "", nil
		}
		if err != nil {
			return "", err
		}
		if rec.Kind != capture.KindSession {
			continue
		}
		info, err := sessionyaml.Parse(rec.YAML)
		if err == nil && info.WeekendInfo.TrackID == trackID &&
			classify.Classify(info, sessionNum).EventContext == classify.ContextCareer {
			return info.WeekendInfo.AIRosterName, nil
		}
	}
}
