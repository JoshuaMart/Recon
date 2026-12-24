package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
)

// activity is what is happening now: the runs in flight and queued, the
// renders, the CT feed, the sync, and what is failing. Behind the session,
// unlike /api/health, since it says why.
func (s *server) activity(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := s.Store.Q
	running, err := q.ActiveRuns(ctx)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	queued, err := q.QueuedRunCount(ctx)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	renders, err := s.renderActivity(ctx)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	ct, err := s.ctActivity(ctx)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	sync, err := s.syncActivity(ctx)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	problems, err := q.FailingComponents(ctx)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"now":      s.now(),
		"runs":     list(running),
		"queued":   queued,
		"renders":  renders,
		"ct":       ct,
		"sync":     sync,
		"problems": list(problems),
	})
}

func (s *server) renderActivity(ctx context.Context) (map[string]any, error) {
	out := map[string]any{"state": s.renderState()}
	if s.Render == nil {
		return out, nil
	}
	queue, err := s.renderQueue(ctx)
	if err != nil {
		return nil, err
	}
	st := s.Render()
	out["in_flight"], out["limit"], out["queue"] = st.InFlight, st.Limit, queue
	return out, nil
}

func (s *server) ctActivity(ctx context.Context) (map[string]any, error) {
	out := map[string]any{"state": s.ctState()}
	if s.CT == nil {
		return out, nil
	}
	session, err := s.Store.Q.LastCTSession(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	out["session"] = session
	return out, nil
}

func (s *server) syncActivity(ctx context.Context) (map[string]any, error) {
	st, err := s.Store.Q.GetSyncState(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]any{
		"state": s.syncState(st), "last_started_at": st.LastStartedAt, "last_success_at": st.LastSuccessAt,
	}
	if syncFailing(st) {
		out["last_error"], out["last_error_at"] = st.LastError, st.LastErrorAt
	}
	return out, nil
}
