package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/JoshuaMart/recon/internal/inventory"
	"github.com/JoshuaMart/recon/internal/scope"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

type programView struct {
	ID                uuid.UUID `json:"id"`
	Origin            string    `json:"origin"`
	Platform          *string   `json:"platform"`
	Slug              *string   `json:"slug"`
	Name              string    `json:"name"`
	Bounty            *bool     `json:"bounty"`
	State             string    `json:"state"`
	ArchivedBy        *string   `json:"archived_by"`
	AutoScan          *string   `json:"auto_scan"`
	EffectiveAutoScan string    `json:"effective_auto_scan"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
	OpenRules         *int32    `json:"open_rules,omitempty"`
	Wildcards         *int32    `json:"wildcards,omitempty"`
}

func (s *server) viewProgram(p sqlcgen.Program) programView {
	eff := s.DefaultAutoScan
	if p.AutoScan != nil {
		eff = *p.AutoScan
	}
	return programView{
		ID: p.ID, Origin: p.Origin, Platform: p.Platform, Slug: p.Slug, Name: p.Name, Bounty: p.Bounty,
		State: p.State, ArchivedBy: p.ArchivedBy, AutoScan: p.AutoScan, EffectiveAutoScan: eff,
		CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}
}

type ruleView struct {
	ID        uuid.UUID  `json:"id"`
	Kind      string     `json:"kind"`
	Matcher   string     `json:"matcher"`
	Pattern   string     `json:"pattern"`
	Origin    string     `json:"origin"`
	Note      *string    `json:"note"`
	ValidFrom time.Time  `json:"valid_from"`
	ValidTo   *time.Time `json:"valid_to"`
	InForce   bool       `json:"in_force"`
}

func viewRule(r sqlcgen.ScopeRule) ruleView {
	return ruleView{
		ID: r.ID, Kind: r.Kind, Matcher: r.Matcher, Pattern: r.Pattern, Origin: r.Origin, Note: r.Note,
		ValidFrom: r.ValidFrom, ValidTo: r.ValidTo, InForce: r.ValidTo == nil,
	}
}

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
			WatchedSince: *w.CtWatchedSince, Names: deref64(w.CtNames), Wildcards: deref64(w.CtWildcards),
			Dropped: deref64(w.CtDropped), LastNameAt: w.CtLastNameAt, LastWildcardAt: w.CtLastWildcardAt,
		}
	}
	return v
}

func deref64(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

type untrackedView struct {
	Value  string    `json:"value"`
	Type   string    `json:"type"`
	Reason string    `json:"reason"`
	Since  time.Time `json:"since"`
}

func (s *server) now() time.Time { return s.Now().UTC().Truncate(time.Microsecond) }

func (s *server) listPrograms(w http.ResponseWriter, r *http.Request) {
	rows, err := s.Store.Q.ListPrograms(r.Context())
	if err != nil {
		s.internal(w, r, err)
		return
	}
	out := make([]programView, 0, len(rows))
	for _, row := range rows {
		v := s.viewProgram(row.Program)
		v.OpenRules, v.Wildcards = &row.OpenRules, &row.Wildcards
		out = append(out, v)
	}
	writeJSON(w, http.StatusOK, map[string]any{"programs": out})
}

func validAutoScan(v *string) bool { return v == nil || *v == "off" || *v == "on_new" }

func (s *server) createProgram(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name     string  `json:"name"`
		Platform *string `json:"platform"`
		AutoScan *string `json:"auto_scan"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	body.Name = strings.TrimSpace(body.Name)
	if body.Name == "" {
		writeError(w, http.StatusBadRequest, "bad_field", "name is required")
		return
	}
	if !validAutoScan(body.AutoScan) {
		writeError(w, http.StatusBadRequest, "bad_field", "auto_scan is off, on_new or null")
		return
	}
	if body.Platform != nil {
		p := strings.ToLower(strings.TrimSpace(*body.Platform))
		body.Platform = &p
	}
	p, err := s.Store.Q.CreateManualProgram(r.Context(), sqlcgen.CreateManualProgramParams{
		Name: body.Name, Platform: body.Platform, AutoScan: body.AutoScan, Now: s.now(),
	})
	if err != nil {
		s.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, s.viewProgram(p))
}

func (s *server) loadProgram(w http.ResponseWriter, r *http.Request, q *sqlcgen.Queries) (sqlcgen.Program, bool) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return sqlcgen.Program{}, false
	}
	p, err := q.GetProgram(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "not_found", "id not found")
		return sqlcgen.Program{}, false
	}
	if err != nil {
		s.internal(w, r, err)
		return sqlcgen.Program{}, false
	}
	return p, true
}

func (s *server) getProgram(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadProgram(w, r, s.Store.Q)
	if !ok {
		return
	}
	ctx := r.Context()
	rules, err := s.Store.Q.ListRules(ctx, p.ID)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	wildcards, err := s.Store.Q.ListWildcards(ctx, sqlcgen.ListWildcardsParams{
		DefaultAutoScan: s.DefaultAutoScan, ProgramID: &p.ID, IncludeInactive: true,
	})
	if err != nil {
		s.internal(w, r, err)
		return
	}
	untracked, err := s.Store.Q.ListUntracked(ctx, p.ID)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	res := struct {
		programView
		Rules     []ruleView      `json:"rules"`
		Wildcards []wildcardView  `json:"wildcards"`
		Untracked []untrackedView `json:"untracked"`
	}{programView: s.viewProgram(p), Rules: []ruleView{}, Wildcards: []wildcardView{}, Untracked: []untrackedView{}}
	for _, rl := range rules {
		res.Rules = append(res.Rules, viewRule(rl))
	}
	for _, wc := range wildcards {
		res.Wildcards = append(res.Wildcards, viewWildcard(wc))
	}
	for _, u := range untracked {
		res.Untracked = append(res.Untracked, untrackedView{u.Value, u.Type, u.Reason, u.FirstSeenAt})
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *server) patchProgram(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name     *string         `json:"name"`
		State    *string         `json:"state"`
		AutoScan json.RawMessage `json:"auto_scan"` // absent: unchanged, null: inherit
	}
	if !readJSON(w, r, &body) {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	s.inTx(w, r, func(q *sqlcgen.Queries) (int, any, error) {
		refuse := func(code int, kind, detail string) (int, any, error) {
			writeError(w, code, kind, detail)
			return 0, nil, errHandled
		}
		// Every field is written back, so the row is locked from its read: an
		// edit or a sync in between would be undone.
		p, err := q.LockProgram(r.Context(), id)
		if errors.Is(err, pgx.ErrNoRows) {
			return refuse(http.StatusNotFound, "not_found", "id not found")
		}
		if err != nil {
			return 0, nil, err
		}
		params := sqlcgen.UpdateProgramParams{
			ID: p.ID, Name: p.Name, State: p.State, ArchivedBy: p.ArchivedBy, AutoScan: p.AutoScan, Now: s.now(),
		}
		if body.Name != nil {
			if p.Origin != "manual" {
				return refuse(http.StatusConflict, "owned_by_sync", "a synced program takes its name from ScopesExtractor")
			}
			if params.Name = strings.TrimSpace(*body.Name); params.Name == "" {
				return refuse(http.StatusBadRequest, "bad_field", "name cannot be empty")
			}
		}
		if body.State != nil && *body.State != p.State {
			switch *body.State {
			case "active", "paused":
				params.State, params.ArchivedBy = *body.State, nil
			case "archived":
				user := "user"
				params.State, params.ArchivedBy = "archived", &user
			default:
				return refuse(http.StatusBadRequest, "bad_field", "state is active, paused or archived")
			}
		}
		if body.AutoScan != nil {
			var v *string
			if err := json.Unmarshal(body.AutoScan, &v); err != nil || !validAutoScan(v) {
				return refuse(http.StatusBadRequest, "bad_field", "auto_scan is off, on_new or null")
			}
			params.AutoScan = v
		}
		updated, err := q.UpdateProgram(r.Context(), params)
		if err != nil {
			return 0, nil, err
		}
		// Due dates follow the state: none on a paused or archived program.
		if err := inventory.SyncSchedule(r.Context(), q, updated.ID, params.Now); err != nil {
			return 0, nil, err
		}
		return http.StatusOK, s.viewProgram(updated), nil
	})
}

type ruleInput struct {
	Kind    *string `json:"kind"`
	Matcher *string `json:"matcher"`
	Pattern *string `json:"pattern"`
	Note    *string `json:"note"`
}

func (s *server) openRule(w http.ResponseWriter, r *http.Request) {
	var body ruleInput
	if !readJSON(w, r, &body) {
		return
	}
	rule, err := scope.ParseRule(deref(body.Kind), deref(body.Matcher), deref(body.Pattern))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_rule", err.Error())
		return
	}
	s.inTx(w, r, func(q *sqlcgen.Queries) (int, any, error) {
		p, ok := s.loadProgram(w, r, q)
		if !ok {
			return 0, nil, errHandled
		}
		now := s.now()
		row, err := scope.OpenRule(r.Context(), q, p.ID, rule, "local", body.Note, now)
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusConflict, "rule_already_open", rule.String()+" is already in force")
			return 0, nil, errHandled
		}
		if err != nil {
			return 0, nil, err
		}
		ref, err := inventory.Refresh(r.Context(), q, p, s.DefaultAutoScan, now)
		if err != nil {
			return 0, nil, err
		}
		return http.StatusCreated, ruleWritten{viewRule(row), ref}, nil
	})
}

func (s *server) patchRule(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ruleInput
		Close bool `json:"close"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	ruleID, ok := pathID(w, r, "rule")
	if !ok {
		return
	}
	s.inTx(w, r, func(q *sqlcgen.Queries) (int, any, error) {
		p, ok := s.loadProgram(w, r, q)
		if !ok {
			return 0, nil, errHandled
		}
		old, err := q.GetRule(r.Context(), sqlcgen.GetRuleParams{ProgramID: p.ID, ID: ruleID})
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "not_found", "rule not found")
			return 0, nil, errHandled
		}
		if err != nil {
			return 0, nil, err
		}
		if old.Origin == "sync" {
			writeError(w, http.StatusConflict, "owned_by_sync", "the sync would put it back: add a local exclusion instead")
			return 0, nil, errHandled
		}
		if old.ValidTo != nil {
			writeError(w, http.StatusConflict, "rule_closed", "a closed rule is history")
			return 0, nil, errHandled
		}
		now := s.now()
		if body.Close {
			if body.Kind != nil || body.Matcher != nil || body.Pattern != nil || body.Note != nil {
				writeError(w, http.StatusBadRequest, "bad_body", "close takes no other field")
				return 0, nil, errHandled
			}
			if _, err := q.CloseRule(r.Context(), sqlcgen.CloseRuleParams{ID: old.ID, Now: now}); err != nil {
				return 0, nil, err
			}
			old.ValidTo = &now
			ref, err := inventory.Refresh(r.Context(), q, p, s.DefaultAutoScan, now)
			if err != nil {
				return 0, nil, err
			}
			return http.StatusOK, ruleWritten{viewRule(old), ref}, nil
		}
		next, err := scope.ParseRule(or(body.Kind, old.Kind), or(body.Matcher, old.Matcher), or(body.Pattern, old.Pattern))
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad_rule", err.Error())
			return 0, nil, errHandled
		}
		note := old.Note
		if body.Note != nil {
			note = body.Note
		}
		if next == (scope.Rule{Kind: old.Kind, Matcher: old.Matcher, Pattern: old.Pattern}) {
			if deref(note) == deref(old.Note) {
				writeError(w, http.StatusBadRequest, "no_change", "the rule would be the same")
				return 0, nil, errHandled
			}
			// Only its note: closed and opened again, an apex would start a new
			// wildcard, without its history and scanned as new.
			row, err := q.SetRuleNote(r.Context(), sqlcgen.SetRuleNoteParams{ID: old.ID, Note: note})
			if err != nil {
				return 0, nil, err
			}
			return http.StatusOK, ruleWritten{ruleView: viewRule(row)}, nil
		}
		// An edit is a close and an open, so the history holds both versions.
		if _, err := q.CloseRule(r.Context(), sqlcgen.CloseRuleParams{ID: old.ID, Now: now}); err != nil {
			return 0, nil, err
		}
		row, err := scope.OpenRule(r.Context(), q, p.ID, next, "local", note, now)
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusConflict, "rule_already_open", next.String()+" is already in force")
			return 0, nil, errHandled
		}
		if err != nil {
			return 0, nil, err
		}
		ref, err := inventory.Refresh(r.Context(), q, p, s.DefaultAutoScan, now)
		if err != nil {
			return 0, nil, err
		}
		return http.StatusOK, ruleWritten{viewRule(row), ref}, nil
	})
}

// ruleWritten is a rule write and what it moved in the inventory, so the
// answer says what happened rather than only "ok".
type ruleWritten struct {
	ruleView
	Inventory inventory.Refreshed `json:"inventory"`
}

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
	s.inTx(w, r, func(q *sqlcgen.Queries) (int, any, error) {
		p, ok := s.loadProgram(w, r, q)
		if !ok {
			return 0, nil, errHandled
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
		// Somebody typed these in to see what they expose: a full now.
		for _, d := range out {
			if d.HostKey == "" {
				continue
			}
			if err := q.ScheduleFullNow(r.Context(), sqlcgen.ScheduleFullNowParams{ProgramID: p.ID, Key: d.HostKey, Now: now}); err != nil {
				return 0, nil, err
			}
		}
		return http.StatusOK, map[string]any{"entries": out}, nil
	})
}

func (s *server) listWildcards(w http.ResponseWriter, r *http.Request) {
	params := sqlcgen.ListWildcardsParams{
		DefaultAutoScan: s.DefaultAutoScan, IncludeInactive: r.URL.Query().Get("inactive") == "true",
	}
	if v := r.URL.Query().Get("program"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad_field", "program is not an id")
			return
		}
		params.ProgramID = &id
	}
	rows, err := s.Store.Q.ListWildcards(r.Context(), params)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	out := make([]wildcardView, 0, len(rows))
	for _, row := range rows {
		out = append(out, viewWildcard(row))
	}
	writeJSON(w, http.StatusOK, map[string]any{"wildcards": out})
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
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "not_found", "id not found")
			return
		}
		s.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "ct_watch": *body.CTWatch})
}

func (s *server) runSync(w http.ResponseWriter, r *http.Request) {
	if s.Sync == nil {
		writeError(w, http.StatusServiceUnavailable, "sync_disabled", "no ScopesExtractor is configured")
		return
	}
	sum, err := s.Sync.Run(r.Context())
	switch {
	case errors.Is(err, scope.ErrRunning):
		writeError(w, http.StatusConflict, "sync_running", err.Error())
	case errors.Is(err, scope.ErrSuspicious):
		writeError(w, http.StatusConflict, "sync_refused", err.Error())
	case err != nil:
		writeError(w, http.StatusBadGateway, "sync_failed", err.Error())
	default:
		writeJSON(w, http.StatusOK, sum)
	}
}

// errHandled tells inTx the handler already answered.
var errHandled = errors.New("handled")

// inTx runs fn in a transaction and answers with what it returns. The
// transaction commits only when fn returns no error.
func (s *server) inTx(w http.ResponseWriter, r *http.Request, fn func(*sqlcgen.Queries) (int, any, error)) {
	tx, err := s.Store.Pool.Begin(r.Context())
	if err != nil {
		s.internal(w, r, err)
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()
	code, v, err := fn(s.Store.Q.WithTx(tx))
	if errors.Is(err, errHandled) {
		return
	}
	if err == nil {
		err = tx.Commit(r.Context())
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	writeJSON(w, code, v)
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func or(p *string, def string) string {
	if p == nil {
		return def
	}
	return *p
}
