package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/JoshuaMart/recon/internal/scope"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// Syncer runs a scope sync pass on demand.
type Syncer interface {
	Run(ctx context.Context) (scope.Summary, error)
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

func (s *server) syncState(st sqlcgen.ScopeSync) string {
	switch {
	case s.Sync == nil:
		return "disabled"
	case syncFailing(st):
		return "failing"
	case st.LastSuccessAt == nil:
		return "pending"
	}
	return "ok"
}

// syncFailing says whether the last pass that ended is a failed one.
func syncFailing(st sqlcgen.ScopeSync) bool {
	return st.LastErrorAt != nil && (st.LastSuccessAt == nil || st.LastErrorAt.After(*st.LastSuccessAt))
}
