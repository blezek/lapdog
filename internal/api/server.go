package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/blezek/lapdog/internal/collector"
	"github.com/blezek/lapdog/internal/config"
	"github.com/blezek/lapdog/internal/garage61"
	"github.com/blezek/lapdog/internal/store"
	"github.com/blezek/lapdog/internal/updater"
	"github.com/blezek/lapdog/internal/web"
)

// LoopbackHost is the only interface the server ever binds.
//
// This is the security model, not a default: the server exposes the user's entire
// racing history with no authentication, so it must be unreachable from any other
// machine. There is deliberately no way to change it.
const LoopbackHost = "127.0.0.1"

// StatusProvider reports the collector's state.
//
// Live is on the same interface rather than an optional one because it is not
// optional: every provider that can report a status can report a frame. The
// implementations are *collector.Collector and lapdogctl's idleStatus, which
// reports a permanently empty present moment because it serves a database with
// no collector behind it, plus one test double.
type StatusProvider interface {
	Status() collector.Status
	Live() collector.Live
}

// ConfigStore reads and persists user settings.
type ConfigStore interface {
	Get() config.Config
	Update(func(config.Config) (config.Config, error)) (config.Config, config.Config, error)
}

// Server serves the JSON API and the embedded user interface.
type Server struct {
	st  *store.Store
	sp  StatusProvider
	cfg ConfigStore
	log *slog.Logger

	sampleMu  sync.Mutex
	sample    *store.Store
	sampleMux *http.ServeMux

	reindexMu     sync.Mutex
	reindexStatus captureReindexStatus
	updates       UpdateCoordinator
	garage        garageProvider
	garageToken   *garage61.LocalTokenStore
	garageState   garageState
	garageWake    chan struct{}
	syncMu        sync.Mutex
	syncPending   pendingSync
}

// UpdateCoordinator is the updater surface exposed to the local API.
type UpdateCoordinator interface {
	Snapshot() updater.Snapshot
	Check(context.Context) error
	Action(context.Context, string) error
}

// New returns a Server.
func New(st *store.Store, sp StatusProvider, cfg ConfigStore, log *slog.Logger) *Server {
	token := garage61.NewLocalTokenStore(config.Garage61TokenPath(filepath.Dir(st.Path())))
	return &Server{st: st, sp: sp, cfg: cfg, log: log, garage: garage61.New(token.Token), garageToken: token, garageWake: make(chan struct{}, 1)}
}

// SetUpdater attaches the process-owned update coordinator.
func (s *Server) SetUpdater(u UpdateCoordinator) { s.updates = u }

// listenAddr returns the address the server binds for a given port.
func listenAddr(port int) string {
	return net.JoinHostPort(LoopbackHost, strconv.Itoa(port))
}

// Handler returns the routed handler.
func (s *Server) Handler() (http.Handler, error) {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/status", s.handleStatus)
	mux.HandleFunc("GET /api/live", s.handleLive)
	s.historyRoutes(mux, "/api/")
	mux.HandleFunc("GET /api/sample/", s.serveSample)
	mux.HandleFunc("GET /api/export", s.handleExport)
	mux.HandleFunc("GET /api/sync", s.handleSyncStatus)
	mux.HandleFunc("POST /api/sync", s.protectMutations(s.handleSync))
	mux.HandleFunc("POST /api/sync/connect", s.protectMutations(s.handleSyncConnect))
	mux.HandleFunc("GET "+syncCallbackPath, s.handleSyncCallback)
	mux.HandleFunc("POST /api/sync/disconnect", s.protectMutations(s.handleSyncDisconnect))
	mux.HandleFunc("POST /api/sync/visibility", s.protectMutations(s.handleSyncVisibility))
	mux.HandleFunc("POST /api/sync/visibility/check", s.protectMutations(s.handleSyncVisibilityCheck))
	mux.HandleFunc("/api/settings", s.protectMutations(s.handleSettings))
	mux.HandleFunc("/api/captures/reindex", s.protectMutations(s.handleCaptureReindex))
	mux.HandleFunc("GET /api/update", s.handleUpdate)
	mux.HandleFunc("POST /api/update/check", s.protectMutations(s.handleUpdateCheck))
	mux.HandleFunc("POST /api/update/action", s.protectMutations(s.handleUpdateAction))
	mux.HandleFunc("GET /api/brake-it/garage61/catalog", s.handleGarageCatalog)
	mux.HandleFunc("/api/brake-it/garage61/token", s.protectMutations(s.handleGarageToken))
	mux.HandleFunc("GET /api/brake-it/garage61/refresh", s.handleGarageRefresh)
	mux.HandleFunc("PUT /api/brake-it/garage61/snooze", s.protectMutations(s.handleGarageSnooze))
	mux.HandleFunc("GET /api/brake-it/garage61/my-combinations", s.handleMyGarageCombinations)
	mux.HandleFunc("/api/brake-it/garage61/queue", s.protectMutations(s.handleGarageQueue))
	mux.HandleFunc("POST /api/brake-it/garage61/queue/{id}/retry", s.protectMutations(s.handleGarageQueueRetry))
	mux.HandleFunc("POST /api/brake-it/garage61/combinations/delete", s.protectMutations(s.handleGarageCombinationsDelete))
	mux.HandleFunc("DELETE /api/brake-it/garage61/combinations/{carId}/{trackId}", s.protectMutations(s.handleGarageCombinationDelete))
	mux.HandleFunc("/api/brake-it/garage61/job", s.protectMutations(s.handleGarageJob))
	mux.HandleFunc("/api/brake-it/scenarios", s.protectMutations(s.handleBrakeScenarios))
	mux.HandleFunc("/api/brake-it/scenarios/{id}", s.protectMutations(s.handleBrakeScenario))
	mux.HandleFunc("/api/brake-it/results", s.protectMutations(s.handleBrakeResults))
	mux.HandleFunc("/api/brake-it/settings", s.protectMutations(s.handleBrakeSettings))
	mux.HandleFunc("/api/brake-it/devices", s.protectMutations(s.handleBrakeDevices))
	mux.HandleFunc("/api/brake-it/devices/{id}", s.protectMutations(s.handleBrakeDevice))

	// Any other /api path is a 404 rather than falling through to the interface,
	// so a typo in an endpoint reads as a missing endpoint and not as a page of
	// HTML.
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		s.fail(w, http.StatusNotFound, fmt.Errorf("no such endpoint: %s", r.URL.Path))
	})

	// Everything else is the interface, served out of the executable.
	ui, err := web.Handler()
	if err != nil {
		return nil, err
	}
	mux.Handle("/", ui)
	return mux, nil
}

// Only historical reads are available in the sample view.
func (s *Server) historyRoutes(mux *http.ServeMux, prefix string) {
	mux.HandleFunc("GET "+prefix+"totals", s.handleTotals)
	mux.HandleFunc("GET "+prefix+"summary", s.handleSummary)
	mux.HandleFunc("GET "+prefix+"daily", s.handleDaily)
	mux.HandleFunc("GET "+prefix+"breakdown", s.handleBreakdown)
	mux.HandleFunc("GET "+prefix+"entities", s.handleEntities)
	mux.HandleFunc("GET "+prefix+"entity", s.handleEntity)
	mux.HandleFunc("GET "+prefix+"pace", s.handlePace)
	mux.HandleFunc("GET "+prefix+"progression", s.handleProgression)
	mux.HandleFunc("GET "+prefix+"rivals", s.handleRivals)
	mux.HandleFunc("GET "+prefix+"racecraft", s.handleRacecraft)
	mux.HandleFunc("GET "+prefix+"quali-pace", s.handleQualiPace)
	mux.HandleFunc("GET "+prefix+"combos", s.handleCombos)
	mux.HandleFunc("GET "+prefix+"ratings", s.handleRatings)
	mux.HandleFunc("GET "+prefix+"sessions", s.handleSessions)
	mux.HandleFunc("GET "+prefix+"sessions/{id}", s.handleSession)
	mux.HandleFunc("GET "+prefix+"sessions/{id}/laps", s.handleSessionLaps)
	mux.HandleFunc("GET "+prefix+"sessions/{id}/positions", s.handleSessionPositions)
	mux.HandleFunc("GET "+prefix+"laps", s.handleLaps)
	mux.HandleFunc("GET "+prefix+"facets", s.handleFacets)
	mux.HandleFunc("GET "+prefix+"filter-bounds", s.handleFilterBounds)
}

func (s *Server) serveSample(w http.ResponseWriter, r *http.Request) {
	// Serialize access to the single in-memory connection, including setup
	// and shutdown. Never substitute the recorder if setup fails.
	s.sampleMu.Lock()
	defer s.sampleMu.Unlock()
	if s.sample == nil {
		st, err := store.OpenSample()
		if err != nil {
			s.fail(w, http.StatusInternalServerError, err)
			return
		}
		s.sample = st
		s.sampleMux = http.NewServeMux()
		(&Server{st: st}).historyRoutes(s.sampleMux, "/api/sample/")
	}
	s.sampleMux.ServeHTTP(w, r)
}

func (s *Server) closeSample() {
	s.sampleMu.Lock()
	defer s.sampleMu.Unlock()
	if s.sample != nil {
		s.sample.Close()
		s.sample = nil
		s.sampleMux = nil
	}
}

// protectMutations prevents a browser on another site from driving LapDog's
// loopback API, and requires an explicit JSON request for every state change.
func (s *Server) protectMutations(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut && r.Method != http.MethodPost &&
			r.Method != http.MethodPatch && r.Method != http.MethodDelete {
			next(w, r)
			return
		}
		media := strings.ToLower(strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0]))
		if media != "application/json" {
			s.fail(w, http.StatusUnsupportedMediaType, errors.New("state-changing requests require application/json"))
			return
		}
		if site := strings.ToLower(r.Header.Get("Sec-Fetch-Site")); site != "" && site != "same-origin" {
			s.fail(w, http.StatusForbidden, errors.New("cross-site requests are not allowed"))
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			u, err := url.Parse(origin)
			if err != nil || u.Scheme != "http" || !strings.EqualFold(u.Host, r.Host) {
				s.fail(w, http.StatusForbidden, errors.New("request origin does not match LapDog"))
				return
			}
		}
		next(w, r)
	}
}

// InterfaceHandler returns the routed handler after confirming that the embedded
// interface is present and usable.
func (s *Server) InterfaceHandler() (http.Handler, error) {
	// Refuse to start without a usable interface.
	//
	// The bundle is generated rather than committed, and //go:embed always finds
	// something because a placeholder keeps it compiling on a clone that has not run
	// the frontend build. So the check has to be explicit: without it the server
	// started happily and served a blank page, which reads as a frontend fault
	// rather than as a build step that was skipped.
	//
	// This lives here, not in Handler, because Handler is also how tests assemble
	// the API. Requiring the bundle there would make every JSON endpoint test
	// depend on a Node toolchain to say anything about JSON.
	if err := web.Check(); err != nil {
		return nil, err
	}
	return s.Handler()
}

// Serve serves h on an already-bound listener.
func (s *Server) Serve(ln net.Listener, h http.Handler) error {
	if h == nil {
		ln.Close()
		return errors.New("api: nil handler")
	}
	addr := ln.Addr().String()
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		ln.Close()
		return fmt.Errorf("api: invalid listener address %q: %w", addr, err)
	}
	srv := &http.Server{
		Addr:              addr,
		Handler:           s.rejectUntrustedHost(h, port),
		ReadHeaderTimeout: 10 * time.Second,
	}
	if err := s.st.RecoverGarageQueue(); err != nil {
		ln.Close()
		return err
	}
	queueCtx, stopQueue := context.WithCancel(context.Background())
	defer stopQueue()
	defer s.closeSample()
	go s.runGarageQueue(queueCtx)
	go s.runDesktopSync(queueCtx, 5*time.Minute)
	s.log.Info("serving user interface", "url", "http://"+addr)
	return srv.Serve(ln)
}

// rejectUntrustedHost prevents a page on a DNS-rebound domain from reading or
// changing the local API. Binding to loopback alone does not validate the Host
// header sent by a browser. The interface's normal URL uses 127.0.0.1; localhost
// is accepted for people who enter it explicitly.
func (s *Server) rejectUntrustedHost(next http.Handler, port string) http.Handler {
	loopback := net.JoinHostPort(LoopbackHost, port)
	localhost := net.JoinHostPort("localhost", port)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != loopback && !strings.EqualFold(r.Host, localhost) {
			s.fail(w, http.StatusForbidden, errors.New("untrusted request host"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// ListenAndServe binds the loopback interface only and serves until the listener
// fails.
func (s *Server) ListenAndServe(port int) error {
	h, err := s.InterfaceHandler()
	if err != nil {
		return err
	}
	addr := listenAddr(port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("api: cannot listen on %s: %w", addr, err)
	}
	return s.Serve(ln, h)
}

// writeJSON sends v as JSON with a 200 status.
func (s *Server) writeJSON(w http.ResponseWriter, v any) {
	s.writeJSONStatus(w, http.StatusOK, v)
}

func (s *Server) writeJSONStatus(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	// The interface is same-origin and the data is local, so caching would only
	// ever serve stale figures.
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		s.log.Error("response encoding failed", "err", err)
	}
}

// fail sends a JSON error body with the given status.
func (s *Server) fail(w http.ResponseWriter, code int, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

// filterOrFail parses the request filter, writing a 400 on failure.
func (s *Server) filterOrFail(w http.ResponseWriter, r *http.Request) (store.Filter, bool) {
	f, err := parseFilter(r.URL.Query())
	if err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return store.Filter{}, false
	}
	return f, true
}

// idOrFail parses the {id} path value, writing a 400 on failure.
func (s *Server) idOrFail(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		s.fail(w, http.StatusBadRequest, fmt.Errorf("%w: id must be an integer", ErrBadRequest))
		return 0, false
	}
	return id, true
}

// notFoundOr500 maps a store error onto the right status.
func (s *Server) notFoundOr500(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		s.fail(w, http.StatusNotFound, err)
		return
	}
	s.fail(w, http.StatusInternalServerError, err)
}
