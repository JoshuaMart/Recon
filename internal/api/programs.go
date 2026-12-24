package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/JoshuaMart/recon/internal/inventory"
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
	return programView{
		ID: p.ID, Origin: p.Origin, Platform: p.Platform, Slug: p.Slug, Name: p.Name, Bounty: p.Bounty,
		State: p.State, ArchivedBy: p.ArchivedBy, AutoScan: p.AutoScan, EffectiveAutoScan: or(p.AutoScan, s.DefaultAutoScan),
		CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}
}

type untrackedView struct {
	Value  string    `json:"value"`
	Type   string    `json:"type"`
	Reason string    `json:"reason"`
	Since  time.Time `json:"since"`
}

func (s *server) listPrograms(w http.ResponseWriter, r *http.Request) {
	rows, err := s.Store.Q.ListPrograms(r.Context())
	if err != nil {
		s.fail(w, r, err)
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

func checkAutoScan(v *string) error {
	if v == nil || *v == "off" || *v == "on_new" {
		return nil
	}
	return badField("auto_scan is off, on_new or null")
}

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
	if err := checkAutoScan(body.AutoScan); err != nil {
		s.fail(w, r, err)
		return
	}
	if body.Platform != nil {
		// Empty is none: stored, it would be a platform without a name.
		if body.Platform = new(strings.ToLower(strings.TrimSpace(*body.Platform))); *body.Platform == "" {
			body.Platform = nil
		}
	}
	p, err := s.Store.Q.CreateManualProgram(r.Context(), sqlcgen.CreateManualProgramParams{
		Name: body.Name, Platform: body.Platform, AutoScan: body.AutoScan, Now: s.now(),
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, s.viewProgram(p))
}

func loadProgram(ctx context.Context, q *sqlcgen.Queries, id uuid.UUID) (sqlcgen.Program, error) {
	p, err := q.GetProgram(ctx, id)
	return p, orNotFound(err, "id")
}

func (s *server) getProgram(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	ctx := r.Context()
	p, err := loadProgram(ctx, s.Store.Q, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	rules, err := s.Store.Q.ListRules(ctx, p.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	wildcards, err := s.Store.Q.ListWildcards(ctx, sqlcgen.ListWildcardsParams{
		DefaultAutoScan: s.DefaultAutoScan, ProgramID: &p.ID, IncludeInactive: true,
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	untracked, err := s.Store.Q.ListUntracked(ctx, p.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	res := struct {
		programView
		Rules     []ruleView      `json:"rules"`
		Wildcards []wildcardView  `json:"wildcards"`
		Untracked []untrackedView `json:"untracked"`
	}{programView: s.viewProgram(p), Rules: []ruleView{}, Wildcards: viewWildcards(wildcards), Untracked: []untrackedView{}}
	for _, rl := range rules {
		res.Rules = append(res.Rules, viewRule(rl))
	}
	for _, u := range untracked {
		res.Untracked = append(res.Untracked, untrackedView{u.Value, u.Type, u.Reason, u.FirstSeenAt})
	}
	writeJSON(w, http.StatusOK, res)
}

type programEdit struct {
	Name     *string         `json:"name"`
	State    *string         `json:"state"`
	AutoScan json.RawMessage `json:"auto_scan"` // absent: unchanged, null: inherit
}

// apply merges the edit into p. Every field is written back, changed or not.
func (e programEdit) apply(p sqlcgen.Program, now time.Time) (sqlcgen.UpdateProgramParams, error) {
	out := sqlcgen.UpdateProgramParams{
		ID: p.ID, Name: p.Name, State: p.State, ArchivedBy: p.ArchivedBy, AutoScan: p.AutoScan, Now: now,
	}
	if e.Name != nil {
		if p.Origin != "manual" {
			return out, refuse(http.StatusConflict, "owned_by_sync", "a synced program takes its name from ScopesExtractor")
		}
		if out.Name = strings.TrimSpace(*e.Name); out.Name == "" {
			return out, badField("name cannot be empty")
		}
	}
	// The same state again keeps who archived it.
	if e.State != nil && *e.State != p.State {
		out.State, out.ArchivedBy = *e.State, nil
		switch *e.State {
		case "active", "paused":
		case "archived":
			out.ArchivedBy = new("user")
		default:
			return out, badField("state is active, paused or archived")
		}
	}
	if e.AutoScan != nil {
		var v *string
		if err := json.Unmarshal(e.AutoScan, &v); err != nil {
			return out, badField("auto_scan is off, on_new or null")
		}
		if err := checkAutoScan(v); err != nil {
			return out, err
		}
		out.AutoScan = v
	}
	return out, nil
}

func (s *server) patchProgram(w http.ResponseWriter, r *http.Request) {
	var body programEdit
	if !readJSON(w, r, &body) {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	s.inTx(w, r, func(q *sqlcgen.Queries) (int, any, error) {
		// Locked from its read: an edit or a sync in between would be undone.
		p, err := q.LockProgram(r.Context(), id)
		if err != nil {
			return 0, nil, orNotFound(err, "id")
		}
		params, err := body.apply(p, s.now())
		if err != nil {
			return 0, nil, err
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
