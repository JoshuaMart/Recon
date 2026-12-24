package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/JoshuaMart/recon/internal/search"
)

func (s *server) searchRequest(r *http.Request) search.Request {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit == 0 {
		limit = 50
	}
	return search.Request{Query: q.Get("q"), View: q.Get("view"), Cursor: q.Get("cursor"), Limit: limit, Now: s.now()}
}

// isQueryError says whether the language refused the query, rather than the
// database failing.
func isQueryError(err error) bool {
	_, syntax := errors.AsType[*search.SyntaxError](err)
	_, query := errors.AsType[*search.QueryError](err)
	return syntax || query
}

// searchError answers a query the language refuses, naming what it refused:
// an empty page would read as an empty inventory.
func (s *server) searchError(w http.ResponseWriter, r *http.Request, err error) {
	if se, ok := errors.AsType[*search.SyntaxError](err); ok {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "syntax_error", "detail": se.Error(), "position": se.Pos})
		return
	}
	if qe, ok := errors.AsType[*search.QueryError](err); ok {
		body := map[string]any{"error": qe.Kind, "detail": qe.Detail, "field": qe.Field}
		if qe.Suggest != "" {
			body["suggest"] = qe.Suggest
		}
		writeJSON(w, http.StatusBadRequest, body)
		return
	}
	if errors.Is(err, search.ErrBadCursor) {
		err = refuse(http.StatusBadRequest, "bad_cursor", err.Error())
	}
	s.fail(w, r, err)
}

func (s *server) search(w http.ResponseWriter, r *http.Request) {
	page, err := search.Search(r.Context(), s.Store.Pool, s.searchRequest(r))
	if err != nil {
		s.searchError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *server) searchFacets(w http.ResponseWriter, r *http.Request) {
	f, err := search.Facets(r.Context(), s.Store.Pool, s.searchRequest(r))
	if err != nil {
		s.searchError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"facets": f})
}

func (s *server) searchFields(w http.ResponseWriter, _ *http.Request) {
	f, has := search.Fields()
	writeJSON(w, http.StatusOK, map[string]any{"fields": f, "has": has})
}
