package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"
)

const (
	syncCallbackPath  = "/api/sync/callback"
	defaultSyncOrigin = "https://lapdog.blezek.com"
	syncBatchSize     = 500
)

type pendingSync struct {
	origin, proof, state string
	expires              time.Time
	public               bool
}

type syncDriver struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type syncConnection struct {
	HasDiscrepancies *bool      `json:"hasDiscrepancies,omitempty"`
	Origin           string     `json:"origin"`
	Driver           syncDriver `json:"driver"`
	Refresh          string     `json:"refresh"`
	Generation       string     `json:"generation,omitempty"`
	Next             string     `json:"next,omitempty"`
	Public           bool       `json:"public"`
	LastSyncedAt     *time.Time `json:"lastSyncedAt,omitempty"`
}

var syncHTTP = &http.Client{
	Timeout:       20 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func syncOrigin(raw string) (string, error) {
	u, err := url.Parse(raw)
	if len(raw) > 512 || err != nil || u.Hostname() == "" || u.User != nil || (u.Path != "" && u.Path != "/") ||
		u.ForceQuery || u.RawQuery != "" || u.Fragment != "" ||
		(u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback()))) {
		return "", errors.New("Use an HTTPS server origin or a loopback HTTP origin")
	}
	return u.Scheme + "://" + u.Host, nil
}

func syncToken() string {
	var token [32]byte
	rand.Read(token[:])
	return base64.RawURLEncoding.EncodeToString(token[:])
}

func readSyncJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	dec.DisallowUnknownFields()
	return dec.Decode(dst) == nil && dec.Decode(new(any)) == io.EOF
}

func callSync(ctx context.Context, origin, path, access string, input, output any) (int, error) {
	body, err := json.Marshal(input)
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, origin+path, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	if access != "" {
		req.Header.Set("Authorization", "Bearer "+access)
	}
	response, err := syncHTTP.Do(req)
	if err != nil {
		return 0, err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusOK && output != nil {
		err = json.NewDecoder(io.LimitReader(response.Body, 4096)).Decode(output)
	}
	return response.StatusCode, err
}

func (s *Server) syncCredentialPath() string {
	return filepath.Join(filepath.Dir(s.st.Path()), "sync-connection")
}

func (s *Server) loadSync() (syncConnection, error) {
	var connection syncConnection
	body, err := readSyncCredential(s.syncCredentialPath())
	if err == nil {
		err = json.Unmarshal(body, &connection)
		if err == nil {
			origin, validation := syncOrigin(connection.Origin)
			if validation != nil || origin != connection.Origin || connection.Refresh == "" {
				err = errors.New("invalid saved sync connection")
			}
		}
	}
	return connection, err
}

func (s *Server) saveSync(connection syncConnection) error {
	body, err := json.Marshal(connection)
	if err != nil {
		return err
	}
	return writeSyncCredential(s.syncCredentialPath(), body)
}

func (s *Server) handleSyncStatus(w http.ResponseWriter, r *http.Request) {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	connection, err := s.loadSync()
	switch {
	case errors.Is(err, os.ErrNotExist):
		s.writeJSON(w, struct {
			Origin string `json:"origin"`
		}{defaultSyncOrigin})
	case err != nil:
		s.fail(w, 500, errors.New("Could not read the saved sync connection"))
	default:
		s.writeJSON(w, syncStatus{
			HasDiscrepancies: connection.HasDiscrepancies,
			Origin:           connection.Origin, Driver: connection.Driver, Public: connection.Public,
			LastSyncedAt: connection.LastSyncedAt, Paused: s.simulatorConnected(),
		})
	}
}

func (s *Server) handleSyncConnect(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Origin string
		Public *bool
	}
	if !readSyncJSON(w, r, &input) {
		s.fail(w, 400, errors.New("Invalid connection request"))
		return
	}
	origin, err := syncOrigin(input.Origin)
	if err != nil {
		s.fail(w, 400, err)
		return
	}
	host, port, err := net.SplitHostPort(r.Host)
	if err != nil || (host != LoopbackHost && host != "localhost") {
		s.fail(w, 400, errors.New("Open LapDog on its loopback address to connect"))
		return
	}
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	_, err = s.loadSync()
	if err == nil {
		s.fail(w, 409, errors.New("Disconnect the current account before connecting another"))
		return
	}
	if !errors.Is(err, os.ErrNotExist) {
		s.fail(w, 500, errors.New("Could not read the saved sync connection"))
		return
	}
	pending := pendingSync{origin, syncToken(), syncToken(), time.Now().Add(12 * time.Minute), input.Public == nil || *input.Public}
	challenge := sha256.Sum256([]byte(pending.proof))
	query := url.Values{
		"sync":            {base64.RawURLEncoding.EncodeToString(challenge[:])},
		"desktopState":    {pending.state},
		"desktopCallback": {"http://" + net.JoinHostPort(host, port) + syncCallbackPath},
	}
	s.syncPending = pending
	s.writeJSON(w, map[string]string{"url": origin + "/auth/garage61?" + query.Encode()})
}

func (s *Server) handleSyncCallback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	pending := s.syncPending
	code := r.URL.Query().Get("code")
	if r.URL.Query().Get("state") != pending.state || pending.state == "" || !time.Now().Before(pending.expires) || len(code) != 43 {
		http.Redirect(w, r, "/sync?connection=failed", http.StatusSeeOther)
		return
	}
	s.syncPending = pendingSync{}
	connection := syncConnection{Origin: pending.origin}
	status, err := callSync(r.Context(), pending.origin, "/api/sync/connect", "", map[string]any{"code": code, "proof": pending.proof, "public": pending.public}, &connection)
	// Bind the credential to the origin selected locally, regardless of the response.
	connection.Origin = pending.origin
	if err != nil || status != http.StatusOK || connection.Refresh == "" || connection.Driver.number() == 0 || len(connection.Driver.Name) > 256 || s.saveSync(connection) != nil {
		http.Redirect(w, r, "/sync?connection=failed", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/sync", http.StatusSeeOther)
}

func (driver syncDriver) number() int {
	id, err := strconv.Atoi(driver.ID)
	if err != nil || id < 1 {
		return 0
	}
	return id
}

type syncStatus struct {
	HasDiscrepancies *bool      `json:"hasDiscrepancies,omitempty"`
	Origin           string     `json:"origin"`
	Driver           syncDriver `json:"driver"`
	Public           bool       `json:"public"`
	LastSyncedAt     *time.Time `json:"lastSyncedAt,omitempty"`
	Paused           bool       `json:"paused"`
}

type syncOutcome struct {
	Synced       int        `json:"synced"`
	Public       bool       `json:"public"`
	LastSyncedAt *time.Time `json:"lastSyncedAt,omitempty"`
	Paused       bool       `json:"paused"`
}

type syncFailure struct {
	status  int
	message string
}

func (s *Server) syncConnection() (syncConnection, *syncFailure) {
	connection, err := s.loadSync()
	if errors.Is(err, os.ErrNotExist) {
		return syncConnection{}, &syncFailure{401, "Connect your Garage 61 account to sync"}
	}
	if err != nil {
		return syncConnection{}, &syncFailure{500, "Could not read the saved sync connection"}
	}
	return connection, nil
}

func (s *Server) renewSync(ctx context.Context, connection syncConnection) (syncConnection, string, *syncFailure) {
	if connection.Next == "" {
		connection.Next = syncToken()
		// Save both values before rotating, so any interrupted exchange can be retried.
		if s.saveSync(connection) != nil {
			return syncConnection{}, "", &syncFailure{500, "Could not update the saved sync connection"}
		}
	}
	var refreshed struct {
		HasDiscrepancies *bool
		Access           string
		Driver           syncDriver
		Public           bool
		Generation       string
	}
	status, err := callSync(ctx, connection.Origin, "/api/sync/refresh", "",
		map[string]string{"refresh": connection.Refresh, "next": connection.Next}, &refreshed)
	if status == http.StatusUnauthorized {
		return syncConnection{}, "", &syncFailure{401, "The sync connection expired or was revoked. Disconnect and reconnect with Garage 61."}
	}
	if err != nil || status != http.StatusOK || refreshed.Access == "" {
		return syncConnection{}, "", &syncFailure{502, "Could not renew the sync connection. Try again."}
	}
	if refreshed.Driver.ID != connection.Driver.ID || refreshed.Driver.number() == 0 || len(refreshed.Driver.Name) > 256 {
		return syncConnection{}, "", &syncFailure{502, "LapDog Server returned a different driver. Disconnect and reconnect."}
	}
	connection.HasDiscrepancies = refreshed.HasDiscrepancies
	connection.Refresh, connection.Next, connection.Driver, connection.Public = connection.Next, "", refreshed.Driver, refreshed.Public
	if refreshed.Generation != "" && refreshed.Generation != connection.Generation {
		connection.Generation = refreshed.Generation
		connection.LastSyncedAt = nil
	}
	if s.saveSync(connection) != nil {
		return syncConnection{}, "", &syncFailure{500, "Could not update the saved sync connection"}
	}
	return connection, refreshed.Access, nil
}

func (s *Server) simulatorConnected() bool {
	if s.sp == nil {
		return false
	}
	status := s.sp.Status()
	return status.Connected || status.Recording
}

func (s *Server) syncDesktopResults(ctx context.Context, force bool) (syncOutcome, *syncFailure) {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	connection, failure := s.syncConnection()
	if failure != nil {
		return syncOutcome{}, failure
	}
	outcome := syncOutcome{Public: connection.Public, LastSyncedAt: connection.LastSyncedAt}
	if s.simulatorConnected() {
		outcome.Paused = true
		return outcome, nil
	}

	driverID := connection.Driver.number()
	generation := connection.Generation
	results, err := s.st.PendingSync(ctx, connection.Origin, driverID, generation, force)
	if err != nil {
		s.log.Error("Could not read results for sync", "error", err)
		return outcome, &syncFailure{500, "Could not read local results"}
	}
	if len(results) == 0 {
		return outcome, nil
	}
	if s.simulatorConnected() {
		outcome.Paused = true
		return outcome, nil
	}

	// The collector can reconnect while a request is in flight. Cancel the
	// request when it next reports that iRacing is connected.
	requestCtx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	go s.cancelSyncWhileDriving(requestCtx, cancel)
	connection, access, failure := s.renewSync(requestCtx, connection)
	if s.syncPaused(requestCtx) {
		outcome.Paused = true
		return outcome, nil
	}
	if failure != nil {
		return outcome, failure
	}
	// The server may have changed since pairing, including a first refresh
	// after upgrading. Rebuild the batch list before acknowledging any rows.
	if connection.Generation != generation {
		outcome.LastSyncedAt = nil
		generation = connection.Generation
		results, err = s.st.PendingSync(ctx, connection.Origin, driverID, generation, force)
		if err != nil {
			return outcome, &syncFailure{500, "Could not read local results"}
		}
	}
	if force {
		if err := s.st.ResetSync(ctx, connection.Origin, driverID); err != nil {
			return outcome, &syncFailure{500, "Could not reset the sync checkpoints."}
		}
	}
	for records := range slices.Chunk(results, syncBatchSize) {
		if s.syncPaused(requestCtx) {
			outcome.Paused = true
			return outcome, nil
		}
		outcome.Public = connection.Public
		status, err := callSync(requestCtx, connection.Origin, "/api/sync/results", access, records, nil)
		if requestCtx.Err() == nil && !s.simulatorConnected() {
			switch {
			case status == http.StatusUnauthorized:
				// A long history can outlast the access token. Renew once for
				// this batch and keep the checkpoint on the original snapshot.
				connection, access, failure = s.renewSync(requestCtx, connection)
				if s.syncPaused(requestCtx) {
					outcome.Paused = true
					return outcome, nil
				}
				if failure != nil {
					return outcome, failure
				}
				if connection.Generation != generation {
					return outcome, &syncFailure{409, "Server history changed during upload. The next sync will resend your completed sessions."}
				}
				outcome.Public = connection.Public
				status, err = callSync(requestCtx, connection.Origin, "/api/sync/results", access, records, nil)
			case err != nil || status >= 500:
				status, err = callSync(requestCtx, connection.Origin, "/api/sync/results", access, records, nil)
			}
		}
		if err != nil || status != http.StatusNoContent {
			if s.syncPaused(requestCtx) {
				outcome.Paused = true
				return outcome, nil
			}
			return outcome, &syncFailure{502, "Could not upload results to LapDog Server. Try again."}
		}
		if err := s.st.AcknowledgeSync(ctx, connection.Origin, driverID, records); err != nil {
			s.log.Error("Could not checkpoint uploaded sessions", "error", err)
			return outcome, &syncFailure{500, "Could not save the uploaded batch. Retry sync."}
		}
		outcome.Synced += len(records)
	}
	now := time.Now().UTC()
	connection.LastSyncedAt = &now
	if s.saveSync(connection) != nil {
		return outcome, &syncFailure{500, "Results were uploaded, but LapDog could not save the sync checkpoint."}
	}
	outcome.LastSyncedAt = &now
	return outcome, nil
}

var errSimulatorConnected = errors.New("iRacing is connected")

func (s *Server) syncPaused(ctx context.Context) bool {
	return s.simulatorConnected() || errors.Is(context.Cause(ctx), errSimulatorConnected)
}

func (s *Server) cancelSyncWhileDriving(ctx context.Context, cancel context.CancelCauseFunc) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if s.simulatorConnected() {
				cancel(errSimulatorConnected)
				return
			}
		}
	}
}

func (s *Server) runDesktopSync(ctx context.Context, interval time.Duration) {
	timer := time.NewTimer(interval)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			outcome, failure := s.syncDesktopResults(ctx, false)
			if failure != nil && failure.status != 401 && ctx.Err() == nil {
				s.log.Warn("Background sync failed", "error", failure.message)
			}
			delay := interval
			if outcome.Paused {
				delay = min(time.Second, interval)
			}
			timer.Reset(delay)
		}
	}
}

func (s *Server) handleSync(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Force bool `json:"force"`
	}
	if r.ContentLength != 0 && !readSyncJSON(w, r, &input) {
		s.fail(w, 400, errors.New("Invalid sync request"))
		return
	}
	outcome, failure := s.syncDesktopResults(r.Context(), input.Force)
	if failure != nil {
		s.fail(w, failure.status, errors.New(failure.message))
		return
	}
	s.writeJSON(w, outcome)
}

func (s *Server) handleSyncVisibilityCheck(w http.ResponseWriter, r *http.Request) {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	connection, failure := s.syncConnection()
	if failure != nil {
		s.fail(w, failure.status, errors.New(failure.message))
		return
	}
	if !s.simulatorConnected() {
		connection, _, failure = s.renewSync(r.Context(), connection)
		if failure != nil {
			s.fail(w, failure.status, errors.New(failure.message))
			return
		}
	}
	s.writeJSON(w, map[string]bool{"public": connection.Public})
}

func (s *Server) handleSyncVisibility(w http.ResponseWriter, r *http.Request) {
	var input struct{ Public *bool }
	if !readSyncJSON(w, r, &input) || input.Public == nil {
		s.fail(w, 400, errors.New("Choose public or private"))
		return
	}
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	connection, failure := s.syncConnection()
	if failure != nil {
		s.fail(w, failure.status, errors.New(failure.message))
		return
	}
	connection, access, failure := s.renewSync(r.Context(), connection)
	if failure != nil {
		s.fail(w, failure.status, errors.New(failure.message))
		return
	}
	status, err := callSync(r.Context(), connection.Origin, "/api/sync/visibility", access,
		map[string]bool{"public": *input.Public}, nil)
	if err != nil || status != http.StatusNoContent {
		s.fail(w, 502, errors.New("Could not save visibility on LapDog Server. Try again."))
		return
	}
	connection.Public = *input.Public
	if s.saveSync(connection) != nil {
		s.fail(w, 500, errors.New("Visibility was saved on LapDog Server. Sync to refresh the local setting."))
		return
	}
	s.writeJSON(w, map[string]bool{"public": connection.Public})
}

func (s *Server) handleSyncDisconnect(w http.ResponseWriter, r *http.Request) {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	connection, err := s.loadSync()
	if errors.Is(err, os.ErrNotExist) {
		s.syncPending = pendingSync{}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err != nil {
		s.fail(w, 500, errors.New("Could not read the saved sync connection"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	status, err := callSync(ctx, connection.Origin, "/api/sync/disconnect", "",
		map[string]string{"refresh": connection.Refresh, "next": connection.Next}, nil)
	revoked := err == nil && status == http.StatusNoContent
	if err := deleteSyncCredential(s.syncCredentialPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		s.fail(w, 500, errors.New("LapDog could not remove the saved credential"))
		return
	}
	s.syncPending = pendingSync{}
	if !revoked {
		s.writeJSON(w, map[string]bool{"revoked": false})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
