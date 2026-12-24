package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/JoshuaMart/recon/internal/search"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// uniqueViolation is PostgreSQL's code for a duplicate key.
const uniqueViolation = "23505"

type savedSearchBody struct {
	Name  *string `json:"name"`
	Query *string `json:"query"`
	View  *string `json:"view"`
	Alert *bool   `json:"alert"`
}

// apply merges the body into cur and checks the result: a saved query the
// language refuses would fail every time it is opened.
func (b savedSearchBody) apply(ctx context.Context, db search.Querier, cur *sqlcgen.SavedSearch, now time.Time) error {
	if b.Name != nil {
		cur.Name = strings.TrimSpace(*b.Name)
	}
	if b.Query != nil {
		cur.Query = strings.TrimSpace(*b.Query)
	}
	if b.View != nil {
		cur.View = *b.View
	}
	if b.Alert != nil {
		cur.Alert = *b.Alert
	}
	switch {
	case cur.Name == "":
		return badField("name is required")
	case cur.View != search.ViewServices && cur.View != search.ViewHosts:
		return badField("view is services or hosts")
	}
	if err := search.Validate(ctx, db, search.Request{Query: cur.Query, View: cur.View, Limit: 1, Now: now}); err != nil {
		if isQueryError(err) {
			return badField("query: " + err.Error())
		}
		return err
	}
	return nil
}

func (s *server) listSavedSearches(w http.ResponseWriter, r *http.Request) {
	rows, err := s.Store.Q.ListSavedSearches(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"saved_searches": list(rows)})
}

// orNameTaken turns the refusal of a second search of the same name into a 409.
func orNameTaken(err error) error {
	if pe, ok := errors.AsType[*pgconn.PgError](err); ok && pe.Code == uniqueViolation {
		return refuse(http.StatusConflict, "exists", "a saved search has that name")
	}
	return err
}

func (s *server) createSavedSearch(w http.ResponseWriter, r *http.Request) {
	var body savedSearchBody
	if !readJSON(w, r, &body) {
		return
	}
	cur := sqlcgen.SavedSearch{View: search.ViewServices}
	if err := body.apply(r.Context(), s.Store.Pool, &cur, s.now()); err != nil {
		s.fail(w, r, err)
		return
	}
	row, err := s.Store.Q.CreateSavedSearch(r.Context(), sqlcgen.CreateSavedSearchParams{
		Name: cur.Name, Query: cur.Query, View: cur.View, Alert: cur.Alert, Now: s.now(),
	})
	if err != nil {
		s.fail(w, r, orNameTaken(err))
		return
	}
	s.evaluateSoon(row.Alert)
	writeJSON(w, http.StatusCreated, row)
}

func (s *server) patchSavedSearch(w http.ResponseWriter, r *http.Request) {
	var body savedSearchBody
	if !readJSON(w, r, &body) {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var alert bool
	saved := s.inTx(w, r, func(q *sqlcgen.Queries) (int, any, error) {
		cur, err := q.GetSavedSearch(r.Context(), id)
		if err != nil {
			return 0, nil, orNotFound(err, "id")
		}
		wasAlert := cur.Alert
		if err := body.apply(r.Context(), s.Store.Pool, &cur, s.now()); err != nil {
			return 0, nil, err
		}
		row, err := q.UpdateSavedSearch(r.Context(), sqlcgen.UpdateSavedSearchParams{
			ID: id, Name: cur.Name, Query: cur.Query, View: cur.View, Alert: cur.Alert, Now: s.now(),
		})
		if err != nil {
			return 0, nil, orNameTaken(err)
		}
		// Off, the matches go: switched on again, it starts over.
		if wasAlert && !row.Alert {
			if err := q.ClearMatches(r.Context(), id); err != nil {
				return 0, nil, err
			}
		}
		alert = row.Alert
		return http.StatusOK, row, nil
	})
	// Once committed: an evaluation started before would not see the change.
	s.evaluateSoon(saved && alert)
}

// evaluateSoon records an alerting search's matches without delay, so what
// enters after it was switched on is not taken for what it already matched.
func (s *server) evaluateSoon(alert bool) {
	if alert && s.Evaluate != nil {
		s.Evaluate()
	}
}

func (s *server) deleteSavedSearch(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	n, err := s.Store.Q.DeleteSavedSearch(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if n == 0 {
		writeError(w, http.StatusNotFound, "not_found", "id not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
