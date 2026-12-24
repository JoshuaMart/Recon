package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/JoshuaMart/recon/internal/inventory"
	"github.com/JoshuaMart/recon/internal/scope"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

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

// ruleWritten is a rule write and what it moved in the inventory, so the
// answer says what happened rather than only "ok".
type ruleWritten struct {
	ruleView
	Inventory inventory.Refreshed `json:"inventory"`
}

type ruleInput struct {
	Kind    *string `json:"kind"`
	Matcher *string `json:"matcher"`
	Pattern *string `json:"pattern"`
	Note    *string `json:"note"`
}

var errRuleClosed = refuse(http.StatusConflict, "rule_closed", "a closed rule is history")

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
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	s.inTx(w, r, func(q *sqlcgen.Queries) (int, any, error) {
		p, err := loadProgram(r.Context(), q, id)
		if err != nil {
			return 0, nil, err
		}
		out, err := s.openLocalRule(r.Context(), q, p, rule, body.Note, s.now())
		if err != nil {
			return 0, nil, err
		}
		return http.StatusCreated, out, nil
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
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	s.inTx(w, r, func(q *sqlcgen.Queries) (int, any, error) {
		ctx := r.Context()
		p, err := loadProgram(ctx, q, id)
		if err != nil {
			return 0, nil, err
		}
		old, err := editableRule(ctx, q, p.ID, ruleID)
		if err != nil {
			return 0, nil, err
		}
		var out ruleWritten
		if body.Close {
			out, err = s.closeRule(ctx, q, p, old, body.ruleInput)
		} else {
			out, err = s.editRule(ctx, q, p, old, body.ruleInput)
		}
		if err != nil {
			return 0, nil, err
		}
		return http.StatusOK, out, nil
	})
}

// editableRule reads a rule the user may change: a local one still in force.
func editableRule(ctx context.Context, q *sqlcgen.Queries, programID, id uuid.UUID) (sqlcgen.ScopeRule, error) {
	rule, err := q.GetRule(ctx, sqlcgen.GetRuleParams{ProgramID: programID, ID: id})
	switch {
	case err != nil:
		return rule, orNotFound(err, "rule")
	case rule.Origin == "sync":
		return rule, refuse(http.StatusConflict, "owned_by_sync", "the sync would put it back: add a local exclusion instead")
	case rule.ValidTo != nil:
		return rule, errRuleClosed
	}
	return rule, nil
}

func (s *server) closeRule(ctx context.Context, q *sqlcgen.Queries, p sqlcgen.Program, old sqlcgen.ScopeRule, in ruleInput) (ruleWritten, error) {
	if in != (ruleInput{}) {
		return ruleWritten{}, refuse(http.StatusBadRequest, "bad_body", "close takes no other field")
	}
	now := s.now()
	if err := endRule(ctx, q, old.ID, now); err != nil {
		return ruleWritten{}, err
	}
	old.ValidTo = &now
	moved, err := inventory.Refresh(ctx, q, p, s.DefaultAutoScan, now)
	return ruleWritten{viewRule(old), moved}, err
}

// editRule changes what a rule says. An edit is a close and an open, so the
// history holds both versions.
func (s *server) editRule(ctx context.Context, q *sqlcgen.Queries, p sqlcgen.Program, old sqlcgen.ScopeRule, in ruleInput) (ruleWritten, error) {
	next, err := scope.ParseRule(or(in.Kind, old.Kind), or(in.Matcher, old.Matcher), or(in.Pattern, old.Pattern))
	if err != nil {
		return ruleWritten{}, refuse(http.StatusBadRequest, "bad_rule", err.Error())
	}
	note := old.Note
	if in.Note != nil {
		note = in.Note
	}
	if next == (scope.Rule{Kind: old.Kind, Matcher: old.Matcher, Pattern: old.Pattern}) {
		if deref(note) == deref(old.Note) {
			return ruleWritten{}, refuse(http.StatusBadRequest, "no_change", "the rule would be the same")
		}
		// Only its note: closed and opened again, an apex would start a new
		// wildcard, without its history and scanned as new.
		row, err := q.SetRuleNote(ctx, sqlcgen.SetRuleNoteParams{ID: old.ID, Note: note})
		return ruleWritten{ruleView: viewRule(row)}, err
	}
	now := s.now()
	if err := endRule(ctx, q, old.ID, now); err != nil {
		return ruleWritten{}, err
	}
	return s.openLocalRule(ctx, q, p, next, note, now)
}

// endRule closes a rule read as open. Another edit may have closed it since:
// going on would open a second rule in place of the one.
func endRule(ctx context.Context, q *sqlcgen.Queries, id uuid.UUID, now time.Time) error {
	n, err := q.CloseRule(ctx, sqlcgen.CloseRuleParams{ID: id, Now: now})
	if err == nil && n == 0 {
		return errRuleClosed
	}
	return err
}

func (s *server) openLocalRule(ctx context.Context, q *sqlcgen.Queries, p sqlcgen.Program, rule scope.Rule, note *string, now time.Time) (ruleWritten, error) {
	row, err := scope.OpenRule(ctx, q, p.ID, rule, "local", note, now)
	if errors.Is(err, pgx.ErrNoRows) {
		return ruleWritten{}, refuse(http.StatusConflict, "rule_already_open", rule.String()+" is already in force")
	}
	if err != nil {
		return ruleWritten{}, err
	}
	moved, err := inventory.Refresh(ctx, q, p, s.DefaultAutoScan, now)
	return ruleWritten{viewRule(row), moved}, err
}
