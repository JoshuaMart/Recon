package api

import (
	"net/http"

	"github.com/JoshuaMart/recon/internal/inventory"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// maxEntries bounds one manual entry request.
const maxEntries = 1000

func (s *server) declareAssets(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Entries []string `json:"entries"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if len(body.Entries) == 0 || len(body.Entries) > maxEntries {
		writeError(w, http.StatusBadRequest, "bad_field", "entries holds 1 to 1000 hosts or URLs")
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	s.inTx(w, r, func(q *sqlcgen.Queries) (int, any, error) {
		p, err := loadProgram(r.Context(), q, id)
		if err != nil {
			return 0, nil, err
		}
		c, _, err := inventory.Rules(r.Context(), q, p.ID)
		if err != nil {
			return 0, nil, err
		}
		now := s.now()
		wr := &inventory.Writer{Q: q, ProgramID: p.ID, Classifier: c, Now: now}
		// Per entry, so three names that went nowhere are visible as such.
		out := make([]inventory.Declared, 0, len(body.Entries))
		for _, e := range body.Entries {
			d, err := wr.Declare(r.Context(), e, "manual")
			if err != nil {
				return 0, nil, err
			}
			out = append(out, d)
		}
		if err := inventory.SyncSchedule(r.Context(), q, p.ID, now); err != nil {
			return 0, nil, err
		}
		// Somebody typed these in to see what they expose: a full, first in line.
		for _, d := range out {
			if d.HostKey == "" {
				continue
			}
			if err := q.ScheduleFullNow(r.Context(), sqlcgen.ScheduleFullNowParams{ProgramID: p.ID, Key: d.HostKey}); err != nil {
				return 0, nil, err
			}
		}
		return http.StatusOK, map[string]any{"entries": out}, nil
	})
}
