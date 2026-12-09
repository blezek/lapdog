package store

import (
	"path/filepath"
	"testing"

	"github.com/blezek/lapdog/internal/capture"
)

func TestReclassifyRecoversCareerContext(t *testing.T) {
	s := openTemp(t)
	captures := t.TempDir()
	name := "practice.lpd"
	w, err := capture.NewWriter(filepath.Join(captures, name), capture.Meta{})
	if err != nil {
		t.Fatal(err)
	}
	writeErr := w.WriteSession(0, 1, []byte(`
WeekendInfo:
 TrackID: 326
 AIRosterName: "Career Roster"
SessionInfo:
 Sessions:
 - SessionNum: 0
   SessionType: Practice
`))
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if writeErr != nil {
		t.Fatal(writeErr)
	}

	id, err := s.UpsertSession(&Session{
		UUID: "career", SessionKey: "career", SessionType: "Practice", EventContext: "AI",
		CaptureFile:        &name,
		ClassifySourceJSON: `{"WeekendInfo":{"TrackID":326},"SessionInfo":{"Sessions":[{"SessionType":"Practice"}]}}`,
	})
	if err != nil {
		t.Fatal(err)
	}
	if n, err := s.ReclassifyFromCaptures(captures); err != nil || n != 1 {
		t.Fatalf("reclassify with capture = %d, %v", n, err)
	}
	got, err := s.SessionByID(id)
	if err != nil || got.EventContext != "Career" {
		t.Fatalf("session %d after backfill = %+v, %v", id, got, err)
	}
	if n, err := s.Reclassify(); err != nil || n != 0 {
		t.Fatalf("reclassify with stored evidence = %d, %v", n, err)
	}
	totals, err := s.Totals(Filter{ExcludeAI: true})
	if err != nil || totals.Sessions != 0 {
		t.Fatalf("human sessions = %d, %v", totals.Sessions, err)
	}
}
