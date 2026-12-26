package runs

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/JoshuaMart/recon/internal/enrich"
	"github.com/JoshuaMart/recon/internal/ingest"
	"github.com/JoshuaMart/recon/internal/lifecycle"
	"github.com/JoshuaMart/recon/internal/store"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// deadlineMargin is how long past its own timeout a run may stay running
// before the sweeper calls it timed out.
const deadlineMargin = 10 * time.Minute

// Scheduler starts queued runs when a slot is free and ingests their reports.
type Scheduler struct {
	Store   *store.Store
	Runner  Runner // nil leaves runs queued
	Log     *slog.Logger
	Slots   int
	Timeout time.Duration
	Ports   []int
	// FirstPorts are tried first, the others only where one answers.
	FirstPorts []int
	Tick       time.Duration
	Now        func() time.Time

	// Verification, when on, queues runs over due hosts, Batch at a time.
	Verification bool
	Batch        int
	ArchiveAfter time.Duration
	Cadences     *lifecycle.Cadences
	Signatures   []ingest.Signature
	Rand         func() float64
	GeoIP        *enrich.GeoIP

	// PublicURL is where a recon message's link points.
	PublicURL string
	// OnIngested is called after a report is ingested: the saved searches
	// have something new to evaluate. Nil does nothing.
	OnIngested func()

	// Jobs follows remote jobs: their state is read and an overdue one is
	// stopped, whatever the runner in effect, so a job started before a
	// switch back to serve is still seen to its end. With StartJobs, recon
	// and verification runs are started as jobs, JobSlots at a time; CT
	// candidates stay on Runner. Jobs reach Recon at CallbackURL with tokens
	// from Tokens: the report's lasts the run's deadline plus Grace, and the
	// job waits ReportTimeout for Recon to take it.
	Jobs          Jobs
	StartJobs     bool
	JobSlots      int
	Tokens        *Tokens
	CallbackURL   string
	Grace         time.Duration
	ReportTimeout time.Duration

	wg        sync.WaitGroup
	lastWatch time.Time
	inbox     inbox

	// reached is set once CallbackURL has answered, reachSince is the first try.
	reached    bool
	reachSince time.Time
}

// Runners as the run table names them.
const (
	onServe    = "serve"
	onScaleway = "scaleway"
)

// Kinds as the run table names them. It requires the wildcard of a recon and
// the targets of the other two.
const (
	kindRecon        = "recon"
	kindVerification = "verification"
	kindCandidate    = "candidate"
)

func (s *Scheduler) now() time.Time { return s.Now().UTC().Truncate(time.Microsecond) }

// inTx runs do in one transaction, committed if it returns no error.
func (s *Scheduler) inTx(ctx context.Context, do func(q *sqlcgen.Queries) error) error {
	tx, err := s.Store.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := do(s.Store.Q.WithTx(tx)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Loop sweeps and starts runs every tick until ctx ends, then waits for the
// runs in flight to give up.
func (s *Scheduler) Loop(ctx context.Context) {
	t := time.NewTicker(s.Tick)
	defer t.Stop()
	for {
		if err := s.Pass(ctx); err != nil && ctx.Err() == nil {
			s.Log.ErrorContext(ctx, "run scheduler", "err", err)
		}
		select {
		case <-ctx.Done():
			s.wg.Wait()
			return
		case <-t.C:
		}
	}
}

// Pass times out overdue runs, queues the hosts due and starts as many queued
// runs as slots allow. An error ends it: the next tick starts over.
func (s *Scheduler) Pass(ctx context.Context) error {
	if err := s.timeOut(ctx); err != nil {
		return err
	}
	if err := s.archiveStale(ctx); err != nil {
		return err
	}
	if n, err := s.Store.Q.DropStrandedRuns(ctx, s.now()); err != nil {
		return err
	} else if n > 0 {
		s.Log.InfoContext(ctx, "queued runs of inactive programs dropped", "count", n)
	}
	// The CT lane runs whether verification is on or not: it only ever
	// probes the names a certificate brought.
	if err := s.enqueueDue(ctx, candidateHosts(s.Store.Q)); err != nil {
		return err
	}
	if s.Verification {
		if err := s.enqueueDue(ctx, verificationHosts(s.Store.Q)); err != nil {
			return err
		}
	}
	return s.start(ctx)
}

// start claims queued runs on each runner and reads the state of the jobs.
func (s *Scheduler) start(ctx context.Context) error {
	// CT candidates always run on serve: a job takes tens of seconds to
	// start, for a run of seconds whose worth is minutes.
	local := []string{kindCandidate}
	if s.Jobs != nil && s.StartJobs {
		// Not reachable yet, they stay queued.
		if s.reachable(ctx) {
			if err := s.claim(ctx, onScaleway, []string{kindRecon, kindVerification}, s.JobSlots, s.startJob); err != nil {
				return err
			}
		}
	} else {
		local = append(local, kindRecon, kindVerification)
	}
	if s.Jobs != nil {
		if err := s.watchJobs(ctx); err != nil {
			return err
		}
	}
	if s.Runner == nil {
		return nil
	}
	return s.claim(ctx, onServe, local, s.Slots, s.execute)
}

// claim starts queued runs of these kinds on one runner while it has free
// slots, and no more than that in a pass: a busy runner puts a run back in the
// queue at once, where it would be claimed again and again.
func (s *Scheduler) claim(ctx context.Context, runner string, kinds []string, slots int, run func(context.Context, sqlcgen.Run)) error {
	for range slots {
		running, err := s.Store.Q.CountRunning(ctx, runner)
		if err != nil {
			return err
		}
		if int(running) >= slots {
			return nil
		}
		now := s.now()
		r, err := s.Store.Q.ClaimQueuedRun(ctx, sqlcgen.ClaimQueuedRunParams{
			Now: now, Deadline: now.Add(s.Timeout + deadlineMargin), Runner: runner, Kinds: kinds,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		s.wg.Go(func() { run(ctx, r) })
	}
	return nil
}

// execute runs one claimed run to its end. Shutting down cancels the call to
// the runner, not the writes that record the outcome.
func (s *Scheduler) execute(callCtx context.Context, r sqlcgen.Run) {
	ctx := context.WithoutCancel(callCtx)
	log := s.Log.With("run", r.ID, "kind", r.Kind)
	req, err := s.request(ctx, r)
	if err != nil {
		s.fail(ctx, r, err.Error())
		log.ErrorContext(ctx, "run not started", "err", err)
		return
	}
	log.InfoContext(ctx, "run started", "domain", req.Domain, "stage", req.Stages)
	raw, err := s.Runner.Run(callCtx, req)
	switch {
	case errors.Is(err, ErrBusy):
		if err := s.Store.Q.RequeueRun(ctx, r.ID); err != nil {
			log.ErrorContext(ctx, "requeue", "err", err)
		}
		return
	case err != nil:
		s.fail(ctx, r, err.Error())
		log.ErrorContext(ctx, "run failed", "err", err)
		return
	}
	sum, err := s.ingest(ctx, r, req.Domain, raw)
	if err != nil {
		s.fail(ctx, r, "ingestion: "+err.Error())
		log.ErrorContext(ctx, "ingestion failed", "err", err)
		return
	}
	log.InfoContext(ctx, "run ingested", "summary", sum)
}

// archiveStale takes assets inactive or unobservable for too long out of the
// scheduler. They are kept: archived is never deleted.
func (s *Scheduler) archiveStale(ctx context.Context) error {
	if s.ArchiveAfter <= 0 {
		return nil
	}
	return s.inTx(ctx, func(q *sqlcgen.Queries) error {
		now := s.now()
		rows, err := q.ArchiveStale(ctx, sqlcgen.ArchiveStaleParams{Before: now.Add(-s.ArchiveAfter), Now: now})
		if err != nil {
			return err
		}
		for _, r := range rows {
			before, _ := json.Marshal(map[string]string{"lifecycle": r.Lifecycle})
			after, _ := json.Marshal(map[string]string{"lifecycle": "archived"})
			if err := q.InsertChange(ctx, sqlcgen.InsertChangeParams{
				AssetID: r.AssetID, ProgramID: r.ProgramID, Kind: "lifecycle_changed", Before: before, After: after, Now: now,
			}); err != nil {
				return err
			}
		}
		return nil
	})
}
