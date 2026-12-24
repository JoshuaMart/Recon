package api

import (
	"net/http"

	"github.com/JoshuaMart/recon/internal/search"
)

// changesPage is a page of the feed.
const changesPage = 100

func (s *server) feedRequest(q, view, run, cursor string) (search.FeedRequest, error) {
	req := search.FeedRequest{Query: q, Cursor: cursor, Limit: changesPage, Now: s.now()}
	switch view {
	case "", "unseen":
		req.Unseen = true
	case "all":
	default:
		return req, badField("view is unseen or all")
	}
	var err error
	req.Run, err = optionalID("run", run)
	return req, err
}

func (s *server) listChanges(w http.ResponseWriter, r *http.Request) {
	v := r.URL.Query()
	req, err := s.feedRequest(v.Get("q"), v.Get("view"), v.Get("run"), v.Get("cursor"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	page, err := search.Feed(r.Context(), s.Store.Pool, req)
	if err != nil {
		s.searchError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *server) unseenChanges(w http.ResponseWriter, r *http.Request) {
	n, err := search.UnseenCount(r.Context(), s.Store.Pool)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"unseen": n, "capped": n >= search.MaxUnseen})
}

// markChangesSeen marks as seen what a feed read shows: the assets behind its
// unseen changes, as opening each of them would.
func (s *server) markChangesSeen(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Q   string `json:"q"`
		Run string `json:"run"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	req, err := s.feedRequest(body.Q, "unseen", body.Run, "")
	if err != nil {
		s.fail(w, r, err)
		return
	}
	n, err := search.MarkSeen(r.Context(), s.Store.Pool, req)
	if err != nil {
		s.searchError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"assets": n})
}
