package api

import (
	"net/http"
	"testing"

	"github.com/blezek/lapdog/internal/store"
)

func TestSampleHistory(t *testing.T) {
	h, _, _ := newTestServer(t)
	var sample, real store.Totals
	get(t, h, "/api/sample/totals?range=90", &sample)
	if sample.Sessions < 20 || sample.Laps == 0 || sample.UniqueCars < 2 || sample.UniqueTracks < 2 {
		t.Fatalf("missing sample history: %+v", sample)
	}
	get(t, h, "/api/totals?range=all", &real)
	if real.Sessions != 2 {
		t.Fatalf("sample changed recorded history: %+v", real)
	}
	for _, path := range []string{"sessions?type=Race", "sessions/1/laps", "facets", "ratings", "daily", "combos", "entities?by=car"} {
		if rec := get(t, h, "/api/sample/"+path, nil); rec.Code != http.StatusOK {
			t.Errorf("%s: %s", path, rec.Body)
		}
	}
	for _, path := range []string{"sync", "export", "settings", "live"} {
		if rec := get(t, h, "/api/sample/"+path, nil); rec.Code != http.StatusNotFound {
			t.Errorf("sample exposes %s: %d", path, rec.Code)
		}
	}
}
