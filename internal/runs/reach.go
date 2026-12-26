package runs

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
)

// reachWait bounds the wait for the callback address to answer. Some networks
// do not let a host call its own public address, which jobs still reach: past
// it, they are started all the same.
const reachWait = 2 * time.Minute

// reachable says whether jobs can be started: they fetch their targets and post
// their report at CallbackURL, which a reverse proxy only routes once this
// process has passed its health check. Checked until it answers once.
func (s *Scheduler) reachable(ctx context.Context) bool {
	if s.reached {
		return true
	}
	now := s.now()
	if s.reachSince.IsZero() {
		s.reachSince = now
	}
	err := s.callCallback(ctx)
	switch waited := now.Sub(s.reachSince); {
	case err == nil:
		s.reached = true
		s.Log.InfoContext(ctx, "the callback address answers, jobs can start", "after", waited.String())
	case ctx.Err() != nil: // shutting down
	case waited >= reachWait:
		s.reached = true
		s.Log.WarnContext(ctx, "the callback address does not answer from here, jobs start all the same", "err", err)
	}
	return s.reached
}

// callCallback asks for the targets of no run, without a token, on the route a
// job calls first. Only Recon refuses it with a 401: a proxy that does not
// route it answers something else.
func (s *Scheduler) callCallback(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	url := strings.TrimRight(s.CallbackURL, "/") + "/runs/" + uuid.Nil.String() + "/targets"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusUnauthorized {
		return fmt.Errorf("%s answers %s", url, res.Status)
	}
	return nil
}
