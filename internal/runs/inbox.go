package runs

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/JoshuaMart/recon/internal/ingest"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// A job hangs up after a few minutes, less than a large report takes to write.
// So a report is stored as it arrives and the job is answered at once, then
// WriteReports writes it.

// maxAttempts is how many times a report is tried before its run fails. Each
// wait is twice the last one, from a minute.
const maxAttempts = 5

// inbox wakes the writing of the reports when one arrives. The database holds
// them: a wake lost costs one tick.
type inbox struct {
	once sync.Once
	wake chan struct{}
}

func (b *inbox) signal() chan struct{} {
	b.once.Do(func() { b.wake = make(chan struct{}, 1) })
	return b.wake
}

// Receive stores the report a job posted. A report Recon cannot read fails the
// run and answers ErrBadReport: FastRecon does not retry a refusal, and a retry
// would carry the same document.
func (s *Scheduler) Receive(ctx context.Context, id uuid.UUID, raw []byte) error {
	r, err := s.jobRun(ctx, id)
	if err != nil {
		return err
	}
	if _, err := parseReport(r.Kind, raw); err != nil {
		s.fail(ctx, r, err.Error())
		return err
	}
	body, err := compress(raw)
	if err != nil {
		return err
	}
	err = s.inTx(ctx, func(q *sqlcgen.Queries) error {
		if err := lockRunning(ctx, q, id); err != nil {
			return err
		}
		now := s.now()
		n, err := q.MarkReported(ctx, sqlcgen.MarkReportedParams{ID: id, Now: now})
		if err != nil {
			return err
		}
		if n == 0 {
			return fmt.Errorf("%w, or its report is already here", ErrRunClosed)
		}
		return q.StoreReport(ctx, sqlcgen.StoreReportParams{RunID: id, Body: body, Now: now})
	})
	if err != nil {
		return err
	}
	s.Log.InfoContext(ctx, "job report received", "run", id, "bytes", len(raw), "stored", len(body))
	select {
	case s.inbox.signal() <- struct{}{}:
	default: // already awake
	}
	return nil
}

// WriteReports writes the reports received, one at a time, until ctx ends. Not
// in Pass: a large one would hold the queue for minutes.
func (s *Scheduler) WriteReports(ctx context.Context) {
	t := time.NewTicker(s.Tick)
	defer t.Stop()
	for {
		for {
			wrote, err := s.WriteReport(ctx)
			if err != nil && ctx.Err() == nil {
				s.Log.ErrorContext(ctx, "reading the reports received", "err", err)
			}
			if !wrote || err != nil {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-s.inbox.signal():
		case <-t.C:
		}
	}
}

// WriteReport writes the next report due, and says whether there was one. A
// report that fails is tried again later from the copy stored: its scan is not
// done twice.
func (s *Scheduler) WriteReport(ctx context.Context) (bool, error) {
	c, err := s.Store.Q.ClaimReport(ctx, s.now())
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	r, err := s.Store.Q.GetRun(ctx, c.RunID)
	if err != nil {
		return false, err
	}
	sum, err := s.writeReport(ctx, r, c.Body)
	log := s.Log.With("run", r.ID, "kind", r.Kind)
	// The end of the process must not keep the outcome from being recorded.
	end := context.WithoutCancel(ctx)
	switch {
	case err == nil:
		log.InfoContext(ctx, "job report ingested", "summary", sum)
	case ctx.Err() != nil:
		return false, s.Store.Q.ReleaseReport(end, r.ID)
	case errors.Is(err, ErrRunClosed) && r.State != "running":
		log.WarnContext(ctx, "report of a closed run dropped", "state", r.State)
		return true, s.Store.Q.DropReport(end, r.ID)
	case c.Attempts >= maxAttempts:
		log.ErrorContext(ctx, "report not written, given up", "attempts", c.Attempts, "err", err)
		s.fail(end, r, "the report could not be written: "+err.Error())
	default:
		log.WarnContext(ctx, "report not written, tried again later", "attempts", c.Attempts, "err", err)
	}
	return true, nil
}

func (s *Scheduler) writeReport(ctx context.Context, r sqlcgen.Run, body []byte) (ingest.Summary, error) {
	raw, err := decompress(body)
	if err != nil {
		return ingest.Summary{}, err
	}
	apex := ""
	if r.WildcardID != nil {
		w, err := s.Store.Q.GetWildcard(ctx, *r.WildcardID)
		if err != nil {
			return ingest.Summary{}, err
		}
		apex = w.Apex
	}
	return s.ingest(ctx, r, apex, raw)
}

func compress(raw []byte) ([]byte, error) {
	var b bytes.Buffer
	z, err := gzip.NewWriterLevel(&b, gzip.BestSpeed)
	if err != nil {
		return nil, err
	}
	if _, err := z.Write(raw); err != nil {
		return nil, err
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func decompress(body []byte) ([]byte, error) {
	z, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(z)
}
