package store

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"
)

func TestSyncResultsIncludesObservedRaceAndCleanLapDetails(t *testing.T) {
	s := openTemp(t)
	const owner = 71
	ended := "2026-08-04T20:30:00Z"
	race := minimalSession("sync/race")
	race.Weather = &Weather{Model: "Realistic"}
	race.DriverUserID, race.EndedAt = intp(owner), &ended
	race.CarID, race.TrackID, race.TrackConfig = intp(15), intp(78), strp("  Grand Prix  ")
	race.StartingPosition, race.FinishPosition = intp(11), intp(6)
	race.FinishClassPosition, race.FieldSize = intp(2), intp(23)
	race.ClassifySourceJSON = `{"SessionInfo":{"Sessions":[{"SessionNum":0,"ResultsOfficial":0},{"SessionNum":2,"ResultsOfficial":1}]}}`
	id, err := s.UpsertSession(race)
	if err != nil {
		t.Fatal(err)
	}
	for _, lap := range []Lap{
		{LapNumber: 0, LapTimeS: f64p(9)},
		{LapNumber: 1, LapTimeS: f64p(49), IsPitLap: true},
		{LapNumber: 2, LapTimeS: f64p(55), IncidentsOnLap: 1},
		{LapNumber: 3, LapTimeS: f64p(0)},
		{LapNumber: 4, LapTimeS: f64p(-1)},
		{LapNumber: 5},
		{LapNumber: 6, LapTimeS: f64p(68.25), Weather: &Weather{DeclaredWet: new(bool)}},
		{LapNumber: 7, LapTimeS: f64p(73)},
		{LapNumber: 8, LapTimeS: f64p(68.25)},
	} {
		lap.SessionID = id
		if _, err := s.InsertLap(&lap); err != nil {
			t.Fatal(err)
		}
	}

	other := minimalSession("sync/other-driver")
	other.DriverUserID, other.EndedAt = intp(owner+1), &ended
	otherID, err := s.UpsertSession(other)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.InsertLap(&Lap{SessionID: otherID, LapNumber: 1, LapTimeS: f64p(14)}); err != nil {
		t.Fatal(err)
	}

	results, err := s.SyncResults(t.Context(), owner)
	if err != nil || len(results) != 1 {
		t.Fatalf("SyncResults: %+v, %v", results, err)
	}
	body, err := json.Marshal(results[0])
	if err != nil {
		t.Fatal(err)
	}
	var actual map[string]any
	if err := json.Unmarshal(body, &actual); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"subsessionId": float64(race.SubsessionID), "sessionNumber": float64(race.SessionNum),
		"carId": float64(15), "trackId": float64(78), "trackConfig": "Grand Prix",
		"startingPosition": float64(11), "finishPosition": float64(6),
		"finishClassPosition": float64(2), "fieldSize": float64(23), "resultsOfficial": true,
		"weather":         map[string]any{"model": "Realistic"},
		"fastestCleanLap": map[string]any{"number": float64(6), "seconds": 68.25, "weather": map[string]any{"declaredWet": false}},
	}
	for key, expected := range want {
		if !reflect.DeepEqual(actual[key], expected) {
			t.Errorf("%s = %#v, want %#v", key, actual[key], expected)
		}
	}
}

func TestSyncResultsIncludesZeroSessionNumber(t *testing.T) {
	s := openTemp(t)
	const owner = 71
	ended := "2026-08-04T20:30:00Z"
	first := minimalSession("sync/first")
	first.SessionNum, first.DriverUserID, first.EndedAt = 0, intp(owner), &ended
	if _, err := s.UpsertSession(first); err != nil {
		t.Fatal(err)
	}
	unknown := minimalSession("sync/unknown")
	unknown.SessionNum, unknown.DriverUserID, unknown.EndedAt = -1, intp(owner), &ended
	if _, err := s.UpsertSession(unknown); err != nil {
		t.Fatal(err)
	}
	results, err := s.SyncResults(t.Context(), owner)
	if err != nil || len(results) != 2 {
		t.Fatalf("SyncResults: %+v, %v", results, err)
	}
	byID := map[string]*int{}
	for _, result := range results {
		byID[result.UUID] = result.SessionNumber
	}
	if got := byID[first.UUID]; got == nil || *got != 0 {
		t.Errorf("First session number = %v, want 0", got)
	}
	if got := byID[unknown.UUID]; got != nil {
		t.Errorf("Unknown session number = %d, want absence", *got)
	}
}

func TestSyncResultsOmitsUnavailableDetails(t *testing.T) {
	s := openTemp(t)
	const owner = 71
	ended := "2026-08-04T20:30:00Z"
	fallbacks := []struct{ sessionType, snapshot string }{
		{"Race", `{"SessionInfo":{"Sessions":[{"SessionNum":1,"ResultsOfficial":1},{"SessionNum":2,"ResultsOfficial":0}]}}`},
		{"Race", `{"SessionInfo":{"Sessions":["invalid entry",{"SessionNum":2,"ResultsOfficial":"1"}]}}`},
		{"Race", `{"SessionInfo":`},
		{"Practice", `{"SessionInfo":{"Sessions":[{"SessionNum":2,"ResultsOfficial":1}]}}`},
	}
	for _, item := range fallbacks {
		rec := minimalSession("sync/" + item.sessionType + "/" + item.snapshot)
		rec.DriverUserID, rec.EndedAt = intp(owner), &ended
		rec.SubsessionID, rec.SessionType, rec.ClassifySourceJSON = 0, item.sessionType, item.snapshot
		rec.CarID, rec.TrackID, rec.TrackConfig = intp(0), intp(-1), strp(" ")
		rec.StartingPosition, rec.FinishPosition = intp(-1), intp(0)
		rec.FinishClassPosition, rec.FieldSize = intp(0), intp(-1)
		id, err := s.UpsertSession(rec)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.InsertLap(&Lap{SessionID: id, LapNumber: 1, LapTimeS: f64p(math.Inf(1))}); err != nil {
			t.Fatal(err)
		}
	}
	results, err := s.SyncResults(t.Context(), owner)
	if err != nil || len(results) != len(fallbacks) {
		t.Fatalf("SyncResults: %+v, %v", results, err)
	}
	for _, result := range results {
		body, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		var actual map[string]any
		if err := json.Unmarshal(body, &actual); err != nil {
			t.Fatal(err)
		}
		for _, field := range []string{"subsessionId", "carId", "trackId", "trackConfig",
			"startingPosition", "finishPosition", "finishClassPosition", "fieldSize", "fastestCleanLap", "resultsOfficial"} {
			if _, present := actual[field]; present {
				t.Errorf("unexpected %s in missing-detail summary %s", field, body)
			}
		}
	}
}

func TestCheckpointsUseUploadedSnapshotAndDestination(t *testing.T) {
	s := openTemp(t)
	ctx := t.Context()
	const origin = "https://one.example"
	end := "2026-08-04T20:30:00Z"
	rec := minimalSession("original")
	rec.DriverUserID, rec.EndedAt = intp(42), &end
	if _, err := s.UpsertSession(rec); err != nil {
		t.Fatal(err)
	}
	pending := func(server string, owner int) []PendingResult {
		t.Helper()
		rows, err := s.PendingSync(ctx, server, owner, "first", false)
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	batch := pending(origin, 42)
	rec.Weather = &Weather{Model: "Static"}
	if _, err := s.UpsertSession(rec); err != nil {
		t.Fatal(err)
	}
	if err := s.AcknowledgeSync(ctx, origin, 42, batch); err != nil {
		t.Fatal(err)
	}
	changed := pending(origin, 42)
	if len(changed) != 1 || changed[0].Weather == nil {
		t.Fatal("weather correction lost during upload")
	}
	if err := s.AcknowledgeSync(ctx, origin, 42, changed); err != nil {
		t.Fatal(err)
	}
	next := minimalSession("new")
	next.DriverUserID, next.EndedAt = intp(42), &end
	if _, err := s.UpsertSession(next); err != nil {
		t.Fatal(err)
	}
	if got := pending(origin, 42); len(got) != 1 || got[0].UUID != next.UUID {
		t.Fatal("expected only the new summary")
	}
	if len(pending("https://two.example", 42)) != 2 {
		t.Fatal("checkpoint leaked to another origin")
	}
	rec.DriverUserID = intp(43)
	if _, err := s.UpsertSession(rec); err != nil {
		t.Fatal(err)
	}
	if len(pending(origin, 43)) != 1 {
		t.Fatal("checkpoint leaked to another driver")
	}
}
