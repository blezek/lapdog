package api

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/blezek/lapdog/internal/collector"
	"github.com/blezek/lapdog/internal/store"
)

func TestSyncSendsOnlyCompletedSessionsForVerifiedDriver(t *testing.T) {
	handler, st, _ := newTestServer(t)
	start, end := "2026-12-17T12:00:00Z", "2026-12-17T13:00:00Z"
	owner, other := 12345, 67890
	for _, session := range []*store.Session{
		{SessionKey: "sync/owner", StartedAt: start, EndedAt: &end, DriverUserID: &owner, LapsCompleted: 10},
		{SessionKey: "sync/other", StartedAt: start, EndedAt: &end, DriverUserID: &other, LapsCompleted: 20},
		{SessionKey: "sync/active", StartedAt: start, DriverUserID: &owner, LapsCompleted: 30},
		{SessionKey: "sync/unknown", StartedAt: start, EndedAt: &end, LapsCompleted: 40},
	} {
		if _, err := st.UpsertSession(session); err != nil {
			t.Fatal(err)
		}
	}
	var challenge, originalNext string
	accessCalls, uploadCalls := 0, 0
	public := true
	code := syncToken()
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/sync/connect":
			var input struct {
				Code, Proof string
				Public      bool
			}
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil || input.Code != code || !input.Public {
				t.Errorf("Unexpected code exchange: %+v %v", input, err)
			}
			hash := sha256.Sum256([]byte(input.Proof))
			if base64.RawURLEncoding.EncodeToString(hash[:]) != challenge {
				t.Error("Exchange proof does not match initial challenge")
			}
			io.WriteString(w, `{"driver":{"id":"12345","name":"Verified Driver"},"refresh":"initial-token","public":true}`)
		case "/api/sync/refresh":
			accessCalls++
			var input struct{ Refresh, Next string }
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil || input.Next == "" {
				t.Errorf("Unexpected refresh: %+v %v", input, err)
			}
			switch accessCalls {
			case 1:
				originalNext = input.Next
				w.WriteHeader(503)
				return
			case 2:
				if input.Refresh != "initial-token" || input.Next != originalNext {
					t.Error("Interrupted rotation must use the same token pair after restart")
				}
			case 3:
				if input.Refresh != originalNext || input.Next == originalNext {
					t.Error("Next sync must rotate the saved successor")
				}
			}
			fmt.Fprintf(w, `{"driver":{"id":"12345","name":"Verified Driver"},"access":"access-token","public":%t,"hasDiscrepancies":%t}`, public, accessCalls == 2)
		case "/api/sync/results":
			uploadCalls++
			if r.Header.Get("Authorization") != "Bearer access-token" {
				t.Error("Missing short-lived upload token")
			}
			var results []store.SyncResult
			if err := json.NewDecoder(r.Body).Decode(&results); err != nil || len(results) != 1 || results[0].Laps != 9+uploadCalls {
				t.Errorf("Unexpected upload: %+v, %v", results, err)
			}
			w.WriteHeader(204)
		case "/api/sync/visibility":
			var setting struct{ Public *bool }
			if r.Header.Get("Authorization") != "Bearer access-token" || json.NewDecoder(r.Body).Decode(&setting) != nil || setting.Public == nil {
				t.Error("Missing authenticated visibility choice")
				w.WriteHeader(400)
				return
			}
			public = *setting.Public
			w.WriteHeader(204)
		case "/api/sync/disconnect":
			w.WriteHeader(204)
		default:
			t.Errorf("Unexpected sync URL: %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer remote.Close()
	t.Cleanup(func() { _ = deleteSyncCredential(New(st, nil, nil, slog.Default()).syncCredentialPath()) })

	call := func(method, path, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "http://127.0.0.1:47047"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
		return w
	}
	var started struct{ URL string }
	begin := call("POST", "/api/sync/connect", fmt.Sprintf(`{"origin":%q}`, remote.URL), 200)
	if err := json.Unmarshal(begin.Body.Bytes(), &started); err != nil {
		t.Fatal(err)
	}
	auth, err := url.Parse(started.URL)
	if err != nil || auth.Query().Get("desktopCallback") != "http://127.0.0.1:47047/api/sync/callback" {
		t.Fatalf("Unexpected callback URL: %v %v", auth, err)
	}
	challenge = auth.Query().Get("sync")
	call("GET", "/api/sync/callback?code="+code+"&state=invalid", "", 303)
	callback := call("GET", "/api/sync/callback?code="+code+"&state="+auth.Query().Get("desktopState"), "", 303)
	if callback.Header().Get("Location") != "/sync" {
		t.Fatalf("Connection failed: %s", callback.Header().Get("Location"))
	}
	status := call("GET", "/api/sync", "", 200)
	if !strings.Contains(status.Body.String(), "Verified Driver") || strings.Contains(status.Body.String(), "initial-token") {
		t.Fatalf("Unexpected browser-facing connection status: %s", status.Body)
	}
	handler, err = New(st, fakeStatus{}, nil, slog.Default()).Handler()
	if err != nil {
		t.Fatal(err)
	}
	call("POST", "/api/sync", "{}", 502)

	connected := fakeStatus{s: collector.Status{Connected: true}}
	srv := New(st, connected, nil, slog.Default())
	handler, err = srv.Handler()
	if err != nil {
		t.Fatal(err)
	}
	skipped := call("POST", "/api/sync", "{}", 200)
	if !strings.Contains(skipped.Body.String(), `"paused":true`) || accessCalls != 1 || uploadCalls != 0 {
		t.Fatalf("sync attempted while connected: %s, refreshes %d, uploads %d", skipped.Body, accessCalls, uploadCalls)
	}

	srv = New(st, fakeStatus{}, nil, slog.Default())
	handler, err = srv.Handler()
	if err != nil {
		t.Fatal(err)
	}
	first := call("POST", "/api/sync", "{}", 200)
	if got := call("GET", "/api/sync", "", 200); !strings.Contains(got.Body.String(), `"hasDiscrepancies":true`) {
		t.Errorf("unexpected discrepancy status: %s", got.Body)
	}
	var successful syncOutcome
	if err := json.Unmarshal(first.Body.Bytes(), &successful); err != nil || successful.Synced != 1 || successful.LastSyncedAt == nil {
		t.Fatalf("first successful upload missing checkpoint: %s", first.Body)
	}

	handler, err = New(st, fakeStatus{}, nil, slog.Default()).Handler()
	if err != nil {
		t.Fatal(err)
	}
	unchanged := call("POST", "/api/sync", "{}", 200)
	var noChange syncOutcome
	if err := json.Unmarshal(unchanged.Body.Bytes(), &noChange); err != nil || noChange.Synced != 0 ||
		noChange.LastSyncedAt == nil || !noChange.LastSyncedAt.Equal(*successful.LastSyncedAt) ||
		accessCalls != 2 || uploadCalls != 1 {
		t.Fatalf("unchanged batch caused a network request or changed the timestamp: %s", unchanged.Body)
	}

	_, err = st.UpsertSession(&store.Session{SessionKey: "sync/owner", StartedAt: start, EndedAt: &end, DriverUserID: &owner, LapsCompleted: 11})
	if err != nil {
		t.Fatal(err)
	}
	call("POST", "/api/sync", "{}", 200)
	if got := call("GET", "/api/sync", "", 200); !strings.Contains(got.Body.String(), `"hasDiscrepancies":false`) {
		t.Errorf("unexpected discrepancy status: %s", got.Body)
	}
	if accessCalls != 3 || uploadCalls != 2 {
		t.Fatalf("changed record was not synced: refreshes %d, uploads %d", accessCalls, uploadCalls)
	}
	result := call("POST", "/api/sync/visibility", `{"public":false}`, 200)
	if result.Body.String() != "{\"public\":false}\n" {
		t.Fatalf("Expected visibility confirmation: %s", result.Body)
	}
	status = call("GET", "/api/sync", "", 200)
	if !strings.Contains(status.Body.String(), `"public":false`) {
		t.Fatalf("Private choice was not saved locally: %s", status.Body)
	}
	call("POST", "/api/sync/disconnect", "{}", 204)
	call("POST", "/api/sync", "{}", 401)
}

func TestBackgroundSyncWaitsForDisconnectAndSkipsUnchangedResults(t *testing.T) {
	_, st, _ := newTestServer(t)
	player := &pausableStatus{s: collector.Status{Connected: true}}
	srv := New(st, player, nil, slog.Default())
	t.Cleanup(func() { _ = deleteSyncCredential(srv.syncCredentialPath()) })

	owner := 42
	end := "2026-12-17T13:00:00Z"
	_, err := st.UpsertSession(&store.Session{
		SessionKey: "sync/background", StartedAt: "2026-12-17T12:00:00Z", EndedAt: &end, DriverUserID: &owner,
	})
	if err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	uploads := make(chan struct{}, 1)
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		switch r.URL.Path {
		case "/api/sync/refresh":
			io.WriteString(w, `{"driver":{"id":"42"},"access":"token"}`)
		case "/api/sync/results":
			w.WriteHeader(http.StatusNoContent)
			select {
			case uploads <- struct{}{}:
			default:
			}
		default:
			t.Errorf("Unexpected background request: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer remote.Close()
	if err := srv.saveSync(syncConnection{Origin: remote.URL, Driver: syncDriver{ID: "42"}, Refresh: "token"}); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	const tick = 20 * time.Millisecond
	go func() {
		defer close(done)
		srv.runDesktopSync(ctx, tick)
	}()
	defer func() { stop(); <-done }()

	time.Sleep(3 * tick)
	if requests.Load() != 0 {
		t.Fatal("background sync contacted the server while iRacing was connected")
	}
	player.mu.Lock()
	player.s.Connected = false
	player.mu.Unlock()
	select {
	case <-uploads:
	case <-time.After(3 * time.Second):
		t.Fatal("background sync did not upload after iRacing disconnected")
	}
	time.Sleep(3 * tick)
	if requests.Load() != 2 {
		t.Fatalf("unchanged background data caused another request: %d", requests.Load())
	}
}

func TestSyncUploadsAllCompletedSessionsInBatches(t *testing.T) {
	_, st, _ := newTestServer(t)
	srv := New(st, fakeStatus{}, nil, slog.Default())
	t.Cleanup(func() { _ = deleteSyncCredential(srv.syncCredentialPath()) })

	const historySize = 5001
	_, err := st.Writer().ExecContext(t.Context(), `
WITH RECURSIVE sequence(n) AS (
  SELECT 1 UNION ALL SELECT n+1 FROM sequence WHERE n < ?
)
INSERT INTO sessions (uuid,session_key,session_num,session_type,event_context,started_at,ended_at,
  classify_source_json,created_at,updated_at,driver_user_id)
SELECT printf('00000000-0000-0000-0000-%012d',n), 'history/'||n, 0, 'Race', 'OfficialRace',
  '2026-12-17T12:00:00Z', '2026-12-17T13:00:00Z', '{}', '2026-12-17T13:00:00Z',
  '2026-12-17T13:00:00Z', 42 FROM sequence`, historySize)
	if err != nil {
		t.Fatal(err)
	}

	seen := make(map[string]bool)
	requests := 0
	failFinalBatch := true
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/sync/refresh":
			io.WriteString(w, `{"driver":{"id":"42"},"access":"token"}`)
		case "/api/sync/results":
			requests++
			var results []store.SyncResult
			if err := json.NewDecoder(r.Body).Decode(&results); err != nil || len(results) == 0 || len(results) > syncBatchSize {
				t.Errorf("Invalid batch with %d summaries: %v", len(results), err)
				w.WriteHeader(400)
				return
			}
			if len(results) == 1 && failFinalBatch {
				w.WriteHeader(503)
				return
			}
			for _, result := range results {
				seen[result.UUID] = true
			}
			w.WriteHeader(204)
		default:
			t.Errorf("Unexpected request: %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer remote.Close()
	if err := srv.saveSync(syncConnection{Origin: remote.URL, Driver: syncDriver{ID: "42"}, Refresh: "token"}); err != nil {
		t.Fatal(err)
	}

	outcome, failure := srv.syncDesktopResults(t.Context(), false)
	if failure == nil || outcome.LastSyncedAt != nil {
		t.Fatalf("Partial upload marked the whole sync complete: %+v, %+v", outcome, failure)
	}
	failFinalBatch = false
	requests = 0
	outcome, failure = srv.syncDesktopResults(t.Context(), false)
	if failure != nil || outcome.Synced != 1 || requests != 1 || len(seen) != historySize || outcome.LastSyncedAt == nil {
		t.Fatalf("Incomplete sync: %+v, %+v, unique records %d", outcome, failure, len(seen))
	}
	before := requests
	outcome, failure = srv.syncDesktopResults(t.Context(), false)
	if failure != nil || requests != before || outcome.Synced != 0 {
		t.Fatalf("Unchanged history was uploaded again: %+v, %+v", outcome, failure)
	}
	// Changing a historical summary should send just that record.
	clear(seen)
	if _, err := st.Writer().Exec("UPDATE sessions SET incidents=2 WHERE session_key='history/4'"); err != nil {
		t.Fatal(err)
	}
	outcome, failure = srv.syncDesktopResults(t.Context(), false)
	if failure != nil || outcome.Synced != 1 || len(seen) != 1 || !seen["00000000-0000-0000-0000-000000000004"] {
		t.Fatalf("historical correction: %+v, %v, uploaded %d", outcome, failure, len(seen))
	}
	clear(seen)
	rec := httptest.NewRecorder()
	srv.handleSync(rec, httptest.NewRequest("POST", "/api/sync", strings.NewReader(`{"force":true}`)))
	if rec.Code != 200 || len(seen) != historySize {
		t.Fatalf("forced sync uploaded %d: %s", len(seen), rec.Body)
	}
	// An interrupted recovery must leave the missing batch pending even
	// when the same sessions were acknowledged before the server restore.
	failFinalBatch = true
	if _, failure := srv.syncDesktopResults(t.Context(), true); failure == nil {
		t.Fatal("expected forced sync failure")
	}
	failFinalBatch = false
	clear(seen)
	outcome, failure = srv.syncDesktopResults(t.Context(), false)
	if failure != nil || outcome.Synced != 1 || len(seen) != 1 {
		t.Fatalf("recovery retry: %+v, %v", outcome, failure)
	}

}

func TestVisibilityCheckUpdatesStoredPreferenceWithoutUploading(t *testing.T) {
	_, st, _ := newTestServer(t)
	player := &pausableStatus{}
	srv := New(st, player, nil, slog.Default())
	t.Cleanup(func() { _ = deleteSyncCredential(srv.syncCredentialPath()) })
	var requests atomic.Int32
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Path != "/api/sync/refresh" {
			t.Errorf("Visibility check attempted %s", r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		io.WriteString(w, `{"driver":{"id":"42"},"access":"token","public":false}`)
	}))
	defer remote.Close()
	if err := srv.saveSync(syncConnection{Origin: remote.URL, Driver: syncDriver{ID: "42"}, Refresh: "token", Public: true}); err != nil {
		t.Fatal(err)
	}
	handler, err := srv.Handler()
	if err != nil {
		t.Fatal(err)
	}
	check := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/sync/visibility/check", strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		out := httptest.NewRecorder()
		handler.ServeHTTP(out, req)
		return out
	}
	out := check()
	connection, err := srv.loadSync()
	if out.Code != 200 || !strings.Contains(out.Body.String(), `"public":false`) ||
		err != nil || connection.Public || connection.LastSyncedAt != nil || requests.Load() != 1 {
		t.Fatalf("Visibility was not reconciled separately from uploads: %d %s, requests %d, error %v", out.Code, out.Body, requests.Load(), err)
	}
	player.mu.Lock()
	player.s.Connected = true
	player.mu.Unlock()
	if out := check(); out.Code != 200 || requests.Load() != 1 {
		t.Fatalf("Visibility check contacted the server while iRacing was connected: %d requests %d", out.Code, requests.Load())
	}
}

func TestSyncAfterDriverHistoryReset(t *testing.T) {
	_, st, _ := newTestServer(t)
	srv := New(st, fakeStatus{}, nil, slog.Default())
	t.Cleanup(func() { _ = deleteSyncCredential(srv.syncCredentialPath()) })
	owner, end := 42, "2026-12-17T13:00:00Z"
	add := func(key string) {
		t.Helper()
		if _, err := st.UpsertSession(&store.Session{
			SessionKey: key, StartedAt: "2026-12-17T12:00:00Z", EndedAt: &end, DriverUserID: &owner,
		}); err != nil {
			t.Fatal(err)
		}
	}
	add("one")
	add("two")

	generation := "original"
	var uploaded []store.SyncResult
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/sync/connect":
			fmt.Fprintf(w, `{"driver":{"id":"42"},"refresh":"token","generation":%q}`, generation)
		case "/api/sync/refresh":
			fmt.Fprintf(w, `{"driver":{"id":"42"},"access":"access","generation":%q}`, generation)
		case "/api/sync/results":
			if err := json.NewDecoder(r.Body).Decode(&uploaded); err != nil {
				t.Error(err)
			}
			w.WriteHeader(204)
		case "/api/sync/disconnect":
			w.WriteHeader(204)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer remote.Close()
	connect := func() {
		t.Helper()
		w := httptest.NewRecorder()
		srv.handleSyncDisconnect(w, httptest.NewRequest("POST", "/api/sync/disconnect", nil))
		if w.Code != 204 {
			t.Fatal(w.Body.String())
		}
		srv.syncPending = pendingSync{origin: remote.URL, state: "ok", proof: syncToken(), expires: time.Now().Add(time.Minute)}
		w = httptest.NewRecorder()
		srv.handleSyncCallback(w, httptest.NewRequest("GET", "/api/sync/callback?state=ok&code="+syncToken(), nil))
		if w.Header().Get("Location") != "/sync" {
			t.Fatal("could not connect")
		}
		// The generation must survive a restart before the first scheduled sync.
		srv = New(st, fakeStatus{}, nil, slog.Default())
	}
	sync := func(want int) {
		t.Helper()
		uploaded = nil
		out, err := srv.syncDesktopResults(t.Context(), false)
		if err != nil || out.Synced != want || len(uploaded) != want {
			t.Fatalf("generation %s: expected %d, sent %d, outcome %+v, failure %v", generation, want, len(uploaded), out, err)
		}
	}
	connect()
	sync(2)
	connect()
	sync(0)
	generation = "after-unban"
	connect()
	sync(2)
	sync(0)
	add("three")
	sync(1)
	// A refresh can reveal a new generation after pending rows were selected.
	generation = "after-reset"
	add("four")
	sync(4)
	sync(0)
}

func TestDisconnectWithoutRemoteRevocation(t *testing.T) {
	for _, mode := range []string{"offline", "rejected"} {
		t.Run(mode, func(t *testing.T) {
			_, st, _ := newTestServer(t)
			srv := New(st, fakeStatus{}, nil, slog.Default())
			remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusUnauthorized)
			}))
			defer remote.Close()
			if mode == "offline" {
				remote.Close()
			}
			if err := srv.saveSync(syncConnection{Origin: remote.URL, Driver: syncDriver{ID: "42"}, Refresh: "token"}); err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			srv.handleSyncDisconnect(w, httptest.NewRequest("POST", "/api/sync/disconnect", nil))
			if w.Code != 200 || !strings.Contains(w.Body.String(), `"revoked":false`) {
				t.Errorf("expected local disconnect warning, got %d %s", w.Code, w.Body)
			}
			w = httptest.NewRecorder()
			srv.handleSyncStatus(w, httptest.NewRequest("GET", "/api/sync", nil))
			if strings.TrimSpace(w.Body.String()) != `{"origin":"`+defaultSyncOrigin+`"}` {
				t.Errorf("expected disconnected status, got %s", w.Body)
			}
		})
	}
}
