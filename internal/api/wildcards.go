package api

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

type wildcardView struct {
	ID          uuid.UUID `json:"id"`
	ProgramID   uuid.UUID `json:"program_id"`
	ProgramName string    `json:"program_name"`
	Platform    *string   `json:"platform"`
	Apex        string    `json:"apex"`
	Active      bool      `json:"active"`
	AutoScan    string    `json:"auto_scan"`
	// CTWatch says whether the certificate feed watches the apex.
	CTWatch     bool       `json:"ct_watch"`
	LastReconAt *time.Time `json:"last_recon_at"`
	AssetsFound int32      `json:"assets_found"`
	CreatedAt   time.Time  `json:"created_at"`
	// CT is what the certificate feed brought under the apex since it is
	// watched; nil when it is not.
	CT *ctCoverage `json:"ct"`
}

type ctCoverage struct {
	WatchedSince   time.Time  `json:"watched_since"`
	Names          int64      `json:"names"`
	Wildcards      int64      `json:"wildcards"`
	Dropped        int64      `json:"dropped"`
	LastNameAt     *time.Time `json:"last_name_at"`
	LastWildcardAt *time.Time `json:"last_wildcard_at"`
}

func viewWildcard(w sqlcgen.ListWildcardsRow) wildcardView {
	v := wildcardView{
		ID: w.ID, ProgramID: w.ProgramID, ProgramName: w.ProgramName, Platform: w.Platform, Apex: w.Apex,
		Active: w.Active, AutoScan: w.AutoScan, CTWatch: w.CtWatch, LastReconAt: w.LastReconAt, AssetsFound: w.AssetsFound,
		CreatedAt: w.CreatedAt,
	}
	if w.CtWatchedSince != nil {
		v.CT = &ctCoverage{
			WatchedSince: *w.CtWatchedSince, Names: deref(w.CtNames), Wildcards: deref(w.CtWildcards),
			Dropped: deref(w.CtDropped), LastNameAt: w.CtLastNameAt, LastWildcardAt: w.CtLastWildcardAt,
		}
	}
	return v
}

func viewWildcards(rows []sqlcgen.ListWildcardsRow) []wildcardView {
	out := make([]wildcardView, 0, len(rows))
	for _, row := range rows {
		out = append(out, viewWildcard(row))
	}
	return out
}

func (s *server) listWildcards(w http.ResponseWriter, r *http.Request) {
	program, err := optionalID("program", r.URL.Query().Get("program"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	rows, err := s.Store.Q.ListWildcards(r.Context(), sqlcgen.ListWildcardsParams{
		DefaultAutoScan: s.DefaultAutoScan, IncludeInactive: r.URL.Query().Get("inactive") == "true", ProgramID: program,
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"wildcards": viewWildcards(rows)})
}

// patchWildcard turns the CT feed on or off for one apex. The feed follows
// within its reload period, as it does for a paused program.
func (s *server) patchWildcard(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		CTWatch *bool `json:"ct_watch"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.CTWatch == nil {
		writeError(w, http.StatusBadRequest, "bad_field", "ct_watch is required")
		return
	}
	if _, err := s.Store.Q.SetWildcardCTWatch(r.Context(), sqlcgen.SetWildcardCTWatchParams{ID: id, CtWatch: *body.CTWatch}); err != nil {
		s.fail(w, r, orNotFound(err, "id"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "ct_watch": *body.CTWatch})
}
