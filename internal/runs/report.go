package runs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/JoshuaMart/recon/internal/ingest"
	"github.com/JoshuaMart/recon/internal/notify"
	"github.com/JoshuaMart/recon/internal/search"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// lockNotAvailable is PostgreSQL's answer to NOWAIT on a locked row.
const lockNotAvailable = "55P03"

// ingest writes the report, finishes the run and does what its kind calls
// for, in one transaction. A run the sweeper already timed out is not
// ingested. apex is empty for a run over targets.
func (s *Scheduler) ingest(ctx context.Context, r sqlcgen.Run, apex string, raw []byte) (ingest.Summary, error) {
	rep, err := parseReport(r.Kind, raw)
	if err != nil {
		return ingest.Summary{}, err
	}
	var sum ingest.Summary
	err = s.inTx(ctx, func(q *sqlcgen.Queries) (err error) {
		if err := lockRunning(ctx, q, r.ID); err != nil {
			return err
		}
		now := s.now()
		sum, err = ingest.Ingest(ctx, q, ingest.Input{
			Run: r, Apex: apex, Report: rep, Now: now, Log: s.Log,
			Signatures: s.Signatures, Cadences: s.Cadences, Rand: s.Rand, Ports: s.Ports, GeoIP: s.GeoIP,
		})
		if err != nil {
			return err
		}
		if err := succeed(ctx, q, r.ID, rep, sum, now); err != nil {
			return err
		}
		switch r.Kind {
		case kindRecon:
			return s.reconFinished(ctx, q, r, apex, sum, now)
		case kindCandidate:
			return s.ctLane(ctx, q, r, now)
		}
		return nil
	})
	if err != nil {
		return ingest.Summary{}, err
	}
	if s.OnIngested != nil {
		s.OnIngested()
	}
	return sum, nil
}

// parseReport reads a report and checks that it answers this kind of run.
func parseReport(kind string, raw []byte) (*ingest.Report, error) {
	rep, err := ingest.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrBadReport, err)
	}
	want := "targets"
	if kind == kindRecon {
		want = "domain"
	}
	if rep.Run.Input != want {
		return nil, fmt.Errorf("%w: a %s report must have input %s, got %q", ErrBadReport, kind, want, rep.Run.Input)
	}
	return rep, nil
}

// lockRunning takes the run for the transaction. One copy at a time: a
// delivery retried while the first is still being written is turned away
// before it redoes the work.
func lockRunning(ctx context.Context, q *sqlcgen.Queries, id uuid.UUID) error {
	_, err := q.LockRunningRun(ctx, id)
	pe, isPg := errors.AsType[*pgconn.PgError](err)
	if errors.Is(err, pgx.ErrNoRows) || (isPg && pe.Code == lockNotAvailable) {
		return fmt.Errorf("%w, or its report is being taken", ErrRunClosed)
	}
	return err
}

// succeed closes the run with what its report said and what it changed.
func succeed(ctx context.Context, q *sqlcgen.Queries, id uuid.UUID, rep *ingest.Report, sum ingest.Summary, now time.Time) error {
	meta, err := json.Marshal(rep.Meta())
	if err != nil {
		return err
	}
	summary, err := json.Marshal(sum)
	if err != nil {
		return err
	}
	n, err := q.FinishRun(ctx, sqlcgen.FinishRunParams{ID: id, State: "succeeded", Now: now, ReportMeta: meta, Ingest: summary})
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("%w (timed out?), report dropped", ErrRunClosed)
	}
	return q.DropReport(ctx, id)
}

// reconFinished dates the wildcard and writes the recon's message.
func (s *Scheduler) reconFinished(ctx context.Context, q *sqlcgen.Queries, r sqlcgen.Run, apex string, sum ingest.Summary, now time.Time) error {
	if err := q.MarkWildcardRecon(ctx, sqlcgen.MarkWildcardReconParams{ID: *r.WildcardID, RunID: &r.ID, Now: now}); err != nil {
		return err
	}
	title := fmt.Sprintf("*.%s finished: %s hosts, %s new, %s new services",
		apex, notify.Count(sum.Hosts), notify.Count(sum.AssetsCreated), notify.Count(sum.ServicesCreated))
	return s.notifyRecon(ctx, q, r.ID, title, "/changes?run="+r.ID.String(), now)
}

// ctLane closes a candidate run in its transaction: the services its full
// found answering HTTP are announced, and the hosts measured or archived leave
// the lane.
func (s *Scheduler) ctLane(ctx context.Context, q *sqlcgen.Queries, r sqlcgen.Run, now time.Time) error {
	full := r.Stage == "full"
	if full {
		// Before the hosts leave: the services are read through the lane.
		if err := s.notifyLive(ctx, q, r, now); err != nil {
			return err
		}
	}
	_, err := q.LeaveCTLane(ctx, sqlcgen.LeaveCTLaneParams{ProgramID: r.ProgramID, Hosts: r.Targets, AfterFull: full, Now: now})
	return err
}

// notifyLive announces the services of the run's hosts seen answering HTTP
// since it started.
func (s *Scheduler) notifyLive(ctx context.Context, q *sqlcgen.Queries, r sqlcgen.Run, now time.Time) error {
	live, err := q.CTLiveServices(ctx, sqlcgen.CTLiveServicesParams{ProgramID: r.ProgramID, Since: *r.StartedAt, Hosts: r.Targets})
	if err != nil || len(live) == 0 {
		return err
	}
	p, err := q.GetProgram(ctx, r.ProgramID)
	if err != nil {
		return err
	}
	shown := live[:min(len(live), notify.MaxItems)]
	items := make([]string, 0, len(shown))
	for _, l := range shown {
		items = append(items, notify.Label(l.Key, l.StatusCode, l.Title))
	}
	return notify.Enqueue(ctx, q, notify.Event{
		Kind: notify.KindCTLive, Group: "ct:" + r.ProgramID.String(), Title: p.Name, Items: items, Count: len(live),
		Link:   strings.TrimRight(s.PublicURL, "/") + "/?view=hosts&q=" + url.QueryEscape("source:certstream program:"+search.Quote(p.Name)),
		Window: notify.CTWindow,
	}, now)
}
