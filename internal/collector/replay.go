package collector

import (
	"strings"

	"github.com/blezek/lapdog/internal/store"
)

// ReplayHistory links captures across one reindex. Session UUIDs are also
// desktop sync IDs, so a rebuild must not publish the same history twice.
type ReplayHistory struct {
	ids   map[string]string
	files map[captureSegment]string
	seen  map[string]bool
}
type captureSegment struct {
	file      string
	sub, num  int
	spectator bool
}

func NewReplayHistory(st *store.Store) (*ReplayHistory, error) {
	h := &ReplayHistory{map[string]string{}, map[captureSegment]string{}, map[string]bool{}}
	rows, err := st.Reader().Query("SELECT session_key,uuid,coalesce(capture_file,''),subsession_id,session_num,session_type='Spectator' FROM sessions")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var key, id string
		var f captureSegment
		if err := rows.Scan(&key, &id, &f.file, &f.sub, &f.num, &f.spectator); err != nil {
			return nil, err
		}
		h.ids[key] = id
		if f.file != "" {
			h.files[f] = key
		}
	}
	return h, rows.Err()
}

func (h *ReplayHistory) match(st *store.Store, seg *Segment, file string) error {
	f := captureSegment{file, seg.SubsessionID, seg.SessionNum, seg.IsSpectator()}
	// Offline session keys contain the original wall time, which can
	// differ from the time the capture writer opened.
	if key := h.files[f]; seg.SubsessionID == 0 && key != "" {
		seg.Key = key
	}
	// Earlier collectors classified spectator visits as competitive sessions.
	// Only migrate an exact file match without an existing spectator key.
	if f.spectator && h.ids[seg.Key] == "" {
		f.spectator = false
		if old := h.files[f]; old != "" && strings.TrimSuffix(seg.Key, ":spectator") == old && !h.seen[old] {
			if _, err := st.Writer().Exec("UPDATE sessions SET session_key=? WHERE session_key=? AND capture_file=?", seg.Key, old, file); err != nil {
				return err
			}
			h.ids[seg.Key] = h.ids[old]
			delete(h.ids, old)
		}
	}
	return nil
}
