package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"runtime"
	"strconv"

	"github.com/blezek/lapdog/internal/collector"
	"github.com/blezek/lapdog/internal/config"
	"github.com/blezek/lapdog/internal/irsdk"
	"github.com/blezek/lapdog/internal/store"
	"github.com/blezek/lapdog/internal/version"
)

// statusResponse is the collector status plus the process-level facts the settings
// screen shows.
type statusResponse struct {
	collector.Status
	Version      string    `json:"version"`
	DatabasePath string    `json:"databasePath"`
	Telemetry    Telemetry `json:"telemetry"`
}

// Telemetry describes where the readings come from, for the settings screen to show
// and for a bug report to quote.
//
// These are facts about the running process, not preferences, which is why nothing
// here is editable: the source is fixed by the simulator, and the paths are derived
// from the data directory the platform dictates.
type Telemetry struct {
	// Source is the shared-memory mapping the reader opens.
	Source string `json:"source"`
	// SourceKind names what that is, because it is the thing most often
	// misunderstood: the reader samples live shared memory, not the .ibt telemetry
	// files iRacing writes to disk.
	SourceKind string `json:"sourceKind"`
	// Available reports whether this build can read live telemetry at all. Only
	// Windows can; elsewhere the interface still serves an existing database.
	Available bool `json:"available"`
	// Platform is the GOOS this binary was built for.
	Platform string `json:"platform"`

	DataDir     string `json:"dataDir"`
	CapturesDir string `json:"capturesDir"`
	LogPath     string `json:"logPath"`
}

// telemetrySupported reports whether this build can read live telemetry at
// all, and the platform it was built for. handleStatus and handleLive both
// quote this under different field names, so the two cannot drift apart the
// way two independent runtime.GOOS checks eventually would.
func telemetrySupported() (supported bool, platform string) {
	return runtime.GOOS == "windows", runtime.GOOS
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	var st collector.Status
	if s.sp != nil {
		st = s.sp.Status()
	}
	// The data directory is the database's parent, so the sibling paths follow from
	// it without the API needing to be told where it lives.
	dbPath := s.st.Path()
	dataDir := filepath.Dir(dbPath)
	available, platform := telemetrySupported()

	s.writeJSON(w, statusResponse{
		Status:       st,
		Version:      version.Version,
		DatabasePath: dbPath,
		Telemetry: Telemetry{
			Source:      irsdk.MemMapFileName,
			SourceKind:  "live shared memory, sampled once per poll interval",
			Available:   available,
			Platform:    platform,
			DataDir:     dataDir,
			CapturesDir: config.CapturesDir(dataDir),
			LogPath:     config.LogPath(dataDir),
		},
	})
}

// liveResponse is the present moment: the last frame, the session it belongs
// to, and the poll interval.
//
// The interval is included so the interface can pace its own polling and
// decide when a frame has gone stale. The server deliberately does not decide
// staleness itself: it does not know when the response will be read.
type liveResponse struct {
	Frame  *collector.LiveFrame `json:"frame"`
	Status collector.Status     `json:"status"`

	IntervalSeconds float64 `json:"intervalSeconds"`

	// Supported reports whether this build can read live telemetry at all,
	// which is a different fact from no simulator being present.
	Supported bool   `json:"supported"`
	Platform  string `json:"platform"`
}

// handleLive serves the collector's view of the present moment.
func (s *Server) handleLive(w http.ResponseWriter, r *http.Request) {
	var live collector.Live
	if s.sp != nil {
		live = s.sp.Live()
	}
	supported, platform := telemetrySupported()
	// The interval is reported exactly as the provider states it. It used to be
	// floored at 1, which fabricated a plausible number for a value the server did
	// not know: New always sets a positive interval, SetInterval rejects anything
	// else, and lapdogctl's idle provider hardcodes 1, so the floor could only ever
	// have fired by inventing an interval nobody had configured.
	s.writeJSON(w, liveResponse{
		Frame:           live.Frame,
		Status:          live.Status,
		IntervalSeconds: live.Status.IntervalSeconds,
		Supported:       supported,
		Platform:        platform,
	})
}

func (s *Server) handleTotals(w http.ResponseWriter, r *http.Request) {
	f, ok := s.filterOrFail(w, r)
	if !ok {
		return
	}
	t, err := s.st.Totals(f)
	if err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	s.writeJSON(w, t)
}

func (s *Server) handleSummary(w http.ResponseWriter, r *http.Request) {
	f, ok := s.filterOrFail(w, r)
	if !ok {
		return
	}
	groupBy := r.URL.Query().Get("group_by")
	if groupBy == "" {
		// The stacked bar is the primary consumer, so its grouping is the natural
		// default rather than an error.
		groupBy = "typecontext"
	}
	rows, err := s.st.Summary(f, groupBy)
	if errors.Is(err, store.ErrBadGroupBy) {
		// An unrecognised grouping is a client mistake, not a server fault.
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	if err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	s.writeJSON(w, rows)
}

// handleBreakdown serves a two-dimensional aggregate for the stacked bars: driving
// time per car or track, split by what the driver was doing.
func (s *Server) handleBreakdown(w http.ResponseWriter, r *http.Request) {
	f, ok := s.filterOrFail(w, r)
	if !ok {
		return
	}
	by := r.URL.Query().Get("by")
	if by == "" {
		by = "car"
	}
	rows, err := s.st.Breakdown(f, by)
	if errors.Is(err, store.ErrBadGroupBy) {
		// An unrecognised dimension is a client mistake, not a server fault.
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	if err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	s.writeJSON(w, rows)
}

func (s *Server) handleDaily(w http.ResponseWriter, r *http.Request) {
	f, ok := s.filterOrFail(w, r)
	if !ok {
		return
	}
	rows, err := s.st.Daily(f)
	if err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	s.writeJSON(w, rows)
}

// listResponse wraps a page of rows with the total match count, so the interface
// can paginate and still say "86 sessions matched".
type listResponse struct {
	Items         any                               `json:"items"`
	Total         int                               `json:"total"`
	EventSessions map[int64]store.RaceEventSessions `json:"eventSessions,omitempty"`
}

func (s *Server) handleSessions(w http.ResponseWriter, r *http.Request) {
	f, ok := s.filterOrFail(w, r)
	if !ok {
		return
	}
	rows, total, err := s.st.ListSessions(f)
	if err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	response := listResponse{Items: rows, Total: total}
	if r.URL.Query().Get("include_event_sessions") == "true" {
		response.EventSessions, err = s.st.RaceEventSessionLinks(rows)
		if err != nil {
			s.fail(w, http.StatusInternalServerError, err)
			return
		}
	}
	s.writeJSON(w, response)
}

func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	id, ok := s.idOrFail(w, r)
	if !ok {
		return
	}
	rec, err := s.st.SessionByID(id)
	if err != nil {
		s.notFoundOr500(w, err)
		return
	}
	s.writeJSON(w, rec)
}

func (s *Server) handleSessionLaps(w http.ResponseWriter, r *http.Request) {
	id, ok := s.idOrFail(w, r)
	if !ok {
		return
	}
	laps, err := s.st.LapsForSession(id)
	if err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	s.writeJSON(w, laps)
}

func (s *Server) handleSessionPositions(w http.ResponseWriter, r *http.Request) {
	id, ok := s.idOrFail(w, r)
	if !ok {
		return
	}
	evs, err := s.st.PositionEventsForSession(id)
	if err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	s.writeJSON(w, evs)
}

func (s *Server) handleLaps(w http.ResponseWriter, r *http.Request) {
	f, err := parseLapFilter(r.URL.Query())
	if err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	rows, total, err := s.st.ListLaps(f)
	if err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	s.writeJSON(w, listResponse{Items: rows, Total: total})
}

// facetsResponse adds the allowlisted grouping names, so the interface does not
// have to hard-code a list the server owns.
type facetsResponse struct {
	store.Facets
	GroupBy     []string `json:"groupBy"`
	BreakdownBy []string `json:"breakdownBy"`
}

func (s *Server) handleFacets(w http.ResponseWriter, r *http.Request) {
	f, err := s.st.Facets()
	if err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	s.writeJSON(w, facetsResponse{
		Facets:      f,
		GroupBy:     store.GroupByNames(),
		BreakdownBy: store.BreakdownNames(),
	})
}

// settingsResponse echoes the saved config and names the fields whose change needs
// a restart, which the interface tells the user about.
type settingsResponse struct {
	Config          config.Config `json:"config"`
	RestartRequired []string      `json:"restartRequired"`
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	if s.cfg == nil {
		s.fail(w, http.StatusInternalServerError, errors.New("no configuration store"))
		return
	}
	switch r.Method {
	case http.MethodGet:
		s.writeJSON(w, s.cfg.Get())

	case http.MethodPut:
		var patch json.RawMessage
		if !s.decodeJSONRequest(w, r, &patch) {
			return
		}
		// Apply a partial body to the current config while holding the store lock.
		// Otherwise two tabs can both read the old config and overwrite each
		// other's changes even when they edit different fields.
		before, next, err := s.cfg.Update(func(current config.Config) (config.Config, error) {
			next := current
			dec := json.NewDecoder(bytes.NewReader(patch))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&next); err != nil {
				return current, fmt.Errorf("%w: %v", ErrBadRequest, err)
			}
			// Validate rather than silently normalising a typed value.
			if err := next.Validate(); err != nil {
				return current, fmt.Errorf("%w: %v", ErrBadRequest, err)
			}
			return next, nil
		})
		if err != nil {
			code := http.StatusInternalServerError
			if errors.Is(err, ErrBadRequest) {
				code = http.StatusBadRequest
			}
			s.fail(w, code, err)
			return
		}
		var restart []string
		if next.Port != before.Port {
			restart = append(restart, "port")
		}
		s.writeJSON(w, settingsResponse{Config: next, RestartRequired: restart})

	default:
		w.Header().Set("Allow", "GET, PUT")
		s.fail(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
	}
}

// requiredInt reads a required integer query parameter.
//
// Absent and unparseable are both client mistakes, and both must be 400 rather than
// a zero that would silently query entity 0.
func (s *Server) requiredInt(w http.ResponseWriter, q url.Values, key string) (int, bool) {
	raw := q.Get(key)
	if raw == "" {
		s.fail(w, http.StatusBadRequest, fmt.Errorf("%w: %s is required", ErrBadRequest, key))
		return 0, false
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		s.fail(w, http.StatusBadRequest,
			fmt.Errorf("%w: %s must be an integer", ErrBadRequest, key))
		return 0, false
	}
	return v, true
}

// dimension reads the by parameter, defaulting to car as /api/breakdown does.
func dimension(q url.Values) string {
	if by := q.Get("by"); by != "" {
		return by
	}
	return "car"
}

// requiredDimension reads a required by parameter, writing a 400 when it is
// absent.
//
// /api/breakdown can default by to car because by only changes how the response
// is grouped: a caller who forgets it sees the wrong shape and can tell. On the
// id-scoped endpoints (/api/entity, /api/pace, /api/progression,
// /api/quali-pace), by also selects which id space id is looked up in. Car ids
// and track ids are independent iRacing integers with no guaranteed disjoint
// ranges, so defaulting by there would let an id meant for one dimension resolve,
// silently and with a 200, against the other. There the same default that is a
// convenience on /api/breakdown would hide a client mistake instead.
func (s *Server) requiredDimension(w http.ResponseWriter, q url.Values) (string, bool) {
	by := q.Get("by")
	if by == "" {
		s.fail(w, http.StatusBadRequest, fmt.Errorf("%w: by is required", ErrBadRequest))
		return "", false
	}
	return by, true
}

func (s *Server) handleEntities(w http.ResponseWriter, r *http.Request) {
	f, ok := s.filterOrFail(w, r)
	if !ok {
		return
	}
	rows, err := s.st.EntityList(f, dimension(r.URL.Query()))
	if errors.Is(err, store.ErrBadGroupBy) {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	if err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	s.writeJSON(w, rows)
}

func (s *Server) handleEntity(w http.ResponseWriter, r *http.Request) {
	f, ok := s.filterOrFail(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	id, ok := s.requiredInt(w, q, "id")
	if !ok {
		return
	}
	by, ok := s.requiredDimension(w, q)
	if !ok {
		return
	}
	st, err := s.st.EntityStats(f, by, id)
	if errors.Is(err, store.ErrBadGroupBy) {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	if err != nil {
		s.notFoundOr500(w, err)
		return
	}
	s.writeJSON(w, st)
}

func (s *Server) handlePace(w http.ResponseWriter, r *http.Request) {
	f, ok := s.filterOrFail(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	id, ok := s.requiredInt(w, q, "id")
	if !ok {
		return
	}
	by, ok := s.requiredDimension(w, q)
	if !ok {
		return
	}
	rows, err := s.st.EntityPace(f, by, id)
	if errors.Is(err, store.ErrBadGroupBy) {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	if err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	s.writeJSON(w, rows)
}

func (s *Server) handleProgression(w http.ResponseWriter, r *http.Request) {
	f, ok := s.filterOrFail(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	id, ok := s.requiredInt(w, q, "id")
	if !ok {
		return
	}
	other, ok := s.requiredInt(w, q, "other")
	if !ok {
		return
	}
	by, ok := s.requiredDimension(w, q)
	if !ok {
		return
	}
	rows, err := s.st.EntityProgression(f, by, id, other)
	if errors.Is(err, store.ErrBadGroupBy) {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	if err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	s.writeJSON(w, rows)
}

func (s *Server) handleRivals(w http.ResponseWriter, r *http.Request) {
	f, ok := s.filterOrFail(w, r)
	if !ok {
		return
	}
	rows, err := s.st.Rivals(f)
	if err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	s.writeJSON(w, rows)
}

func (s *Server) handleRacecraft(w http.ResponseWriter, r *http.Request) {
	f, ok := s.filterOrFail(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	id, ok := s.requiredInt(w, q, "id")
	if !ok {
		return
	}
	by, ok := s.requiredDimension(w, q)
	if !ok {
		return
	}
	got, err := s.st.Racecraft(f, by, id)
	if errors.Is(err, store.ErrBadGroupBy) {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	if err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	s.writeJSON(w, got)
}

func (s *Server) handleQualiPace(w http.ResponseWriter, r *http.Request) {
	f, ok := s.filterOrFail(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	id, ok := s.requiredInt(w, q, "id")
	if !ok {
		return
	}
	by, ok := s.requiredDimension(w, q)
	if !ok {
		return
	}
	got, err := s.st.QualifyingVsRace(f, by, id)
	if errors.Is(err, store.ErrBadGroupBy) {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	if err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	s.writeJSON(w, got)
}

// handleRatings serves the driver's identity and rating progression.
//
// Filtered like every other aggregate, so the movement it reports is the movement
// over the range the interface is displaying rather than over all history.
func (s *Server) handleRatings(w http.ResponseWriter, r *http.Request) {
	f, ok := s.filterOrFail(w, r)
	if !ok {
		return
	}
	out, err := s.st.Ratings(f)
	if err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	s.writeJSON(w, out)
}

func (s *Server) handleCombos(w http.ResponseWriter, r *http.Request) {
	f, ok := s.filterOrFail(w, r)
	if !ok {
		return
	}
	// top is optional; the store clamps a missing or non-positive value. Named
	// "top" rather than "limit" on the wire: Filter already has its own "limit"
	// for pagination, and reusing the key would let the two silently collide.
	limit := 0
	if raw := r.URL.Query().Get("top"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil {
			s.fail(w, http.StatusBadRequest,
				fmt.Errorf("%w: top must be an integer", ErrBadRequest))
			return
		}
		limit = v
	}
	cells, err := s.st.TopCombos(f, limit)
	if err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	s.writeJSON(w, cells)
}
