package runs

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/JoshuaMart/recon/internal/notify"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// Recover fails the runs a stopped process left running: a synchronous call
// does not survive its caller. A recon among them is announced, as any recon
// that ends.
func (s *Scheduler) Recover(ctx context.Context) error {
	return s.inTx(ctx, func(q *sqlcgen.Queries) error {
		now := s.now()
		rows, err := q.FailInterruptedRuns(ctx, now)
		if err != nil {
			return err
		}
		for _, r := range rows {
			if r.Kind != kindRecon {
				continue
			}
			if err := s.reconEnded(ctx, q, r.ID, *r.WildcardID, "failed: interrupted by a restart", now); err != nil {
				return err
			}
		}
		if len(rows) > 0 {
			s.Log.WarnContext(ctx, "runs interrupted by a restart marked failed", "count", len(rows))
		}
		return nil
	})
}

// fail ends a run that brought no report, or one that cannot be written, with its message when it is a
// recon, in one transaction. A run already closed is left as it is.
func (s *Scheduler) fail(ctx context.Context, r sqlcgen.Run, msg string) {
	err := s.inTx(ctx, func(q *sqlcgen.Queries) error {
		now := s.now()
		n, err := q.FinishRun(ctx, sqlcgen.FinishRunParams{ID: r.ID, State: "failed", Now: now, Error: &msg})
		if err != nil || n == 0 {
			return err
		}
		if err := q.DropReport(ctx, r.ID); err != nil || r.Kind != kindRecon {
			return err
		}
		return s.reconEnded(ctx, q, r.ID, *r.WildcardID, "failed: "+msg, now)
	})
	if err != nil {
		s.Log.ErrorContext(ctx, "finishing run", "run", r.ID, "err", err)
	}
}

// timeOut ends the runs past their deadline, a recon with its message, then
// stops their jobs: a job does not outlive the run it belongs to.
func (s *Scheduler) timeOut(ctx context.Context) error {
	var jobs []string
	err := s.inTx(ctx, func(q *sqlcgen.Queries) error {
		now := s.now()
		rows, err := q.TimeOutRuns(ctx, now)
		if err != nil {
			return err
		}
		for _, r := range rows {
			s.Log.WarnContext(ctx, "run timed out", "run", r.ID)
			if r.Kind == kindRecon {
				if err := s.reconEnded(ctx, q, r.ID, *r.WildcardID, "timed out", now); err != nil {
					return err
				}
			}
			if s.Jobs != nil && r.Runner == onScaleway && r.ExternalID != nil {
				jobs = append(jobs, *r.ExternalID)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, id := range jobs {
		// Even while shutting down: the run is closed, nothing would stop its
		// job later.
		if err := s.Jobs.Stop(context.WithoutCancel(ctx), id); err != nil {
			s.Log.ErrorContext(ctx, "stopping a timed out job", "job", id, "err", err)
		}
	}
	return nil
}

// maxEnding bounds what a recon's message says of its ending: a runner's
// error can be a whole answer.
const maxEnding = 200

// reconEnded writes the message of a recon that ended without a report.
func (s *Scheduler) reconEnded(ctx context.Context, q *sqlcgen.Queries, id, wildcard uuid.UUID, what string, now time.Time) error {
	w, err := q.GetWildcard(ctx, wildcard)
	if err != nil {
		return err
	}
	if r := []rune(what); len(r) > maxEnding {
		what = string(r[:maxEnding-1]) + "…"
	}
	return s.notifyRecon(ctx, q, id, "*."+w.Apex+" "+what, "/runs/"+id.String(), now)
}

// notifyRecon records the message of a recon that ended: you started it, or
// auto-scan did.
func (s *Scheduler) notifyRecon(ctx context.Context, q *sqlcgen.Queries, id uuid.UUID, title, path string, now time.Time) error {
	return notify.Enqueue(ctx, q, notify.Event{
		Kind: notify.KindReconFinished, Group: "run:" + id.String(), Title: title,
		Link: strings.TrimRight(s.PublicURL, "/") + path,
	}, now)
}
