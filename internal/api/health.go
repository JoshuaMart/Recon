package api

import (
	"context"
	"net/http"
	"time"

	"github.com/JoshuaMart/recon/internal/version"
)

type healthResponse struct {
	Status   string `json:"status"`
	Version  string `json:"version"`
	Database string `json:"database"`
	Sync     string `json:"sync,omitempty"`
	Render   string `json:"render,omitempty"`
	CT       string `json:"ct,omitempty"`
	// RenderQueue is the number of renders due, per priority: high, normal, low.
	RenderQueue map[string]int `json:"render_queue,omitempty"`
}

// health answers 200 when the database answers, 503 otherwise. It is public,
// so it says how each component is, never why.
func (s *server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	res := healthResponse{Status: "ok", Version: version.Version, Database: "ok"}
	if err := s.DB.Ping(ctx); err != nil {
		s.Log.WarnContext(ctx, "health: the database does not answer", "err", err)
		res.Status, res.Database = "degraded", "unreachable"
		writeJSON(w, http.StatusServiceUnavailable, res)
		return
	}
	if s.Store != nil {
		s.componentsHealth(ctx, &res)
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *server) componentsHealth(ctx context.Context, res *healthResponse) {
	res.Sync, res.Render, res.CT = "disabled", s.renderState(), s.ctState()
	if s.Sync != nil {
		st, err := s.Store.Q.GetSyncState(ctx)
		res.Sync = s.syncState(st)
		if err != nil {
			s.Log.WarnContext(ctx, "health: sync state", "err", err)
			res.Sync = "unknown"
		}
	}
	if s.Render != nil {
		queue, err := s.renderQueue(ctx)
		if err != nil {
			s.Log.WarnContext(ctx, "health: render queue", "err", err)
		}
		res.RenderQueue = queue
	}
	if res.Sync == "failing" || res.Render == "unreachable" {
		res.Status = "degraded"
	}
}

func (s *server) renderState() string {
	switch {
	case s.Render == nil:
		return "disabled"
	case s.Render().Healthy:
		return "ok"
	}
	return "unreachable"
}

func (s *server) ctState() string {
	switch {
	case s.CT == nil:
		return "disabled"
	case s.CT():
		return "ok"
	}
	return "disconnected"
}

// renderQueue is the number of renders due, per priority.
func (s *server) renderQueue(ctx context.Context) (map[string]int, error) {
	rows, err := s.Store.Q.RenderQueueDepth(ctx, s.now())
	if err != nil {
		return nil, err
	}
	names := map[int16]string{2: "high", 1: "normal", 0: "low"}
	queue := map[string]int{"high": 0, "normal": 0, "low": 0}
	for _, r := range rows {
		queue[names[r.RenderPriority]] = int(r.Depth)
	}
	return queue, nil
}
