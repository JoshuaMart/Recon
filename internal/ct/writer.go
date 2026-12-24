package ct

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/JoshuaMart/recon/internal/inventory"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// flushEvery is how often the counters are written.
const flushEvery = 30 * time.Second

// write is the writer: it claims the matched names, reloads the apexes when
// due and flushes the counters, until ctx ends.
func (s *Stream) write(ctx context.Context, work <-chan match) {
	t := time.NewTicker(flushEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.Flush(context.WithoutCancel(ctx))
			s.reloadIfDue(ctx)
		case m := <-work:
			if err := s.writeMatch(ctx, m); err != nil && ctx.Err() == nil {
				s.Log.ErrorContext(ctx, "ct: writing a candidate", "name", m.name, "err", err)
			}
		}
	}
}

// writeMatch writes one name for each wildcard it falls under. One that fails
// does not keep the others out.
func (s *Stream) writeMatch(ctx context.Context, m match) error {
	var errs []error
	for _, t := range m.targets {
		errs = append(errs, s.claim(ctx, t, m.name, m.cert))
	}
	return errors.Join(errs...)
}

// Handle writes what one certificate brings, synchronously: the reader's and
// the writer's work in one call, for tests.
func (s *Stream) Handle(ctx context.Context, cert Certificate) error {
	var errs []error
	for _, m := range s.matches(cert) {
		errs = append(errs, s.writeMatch(ctx, m))
	}
	return errors.Join(errs...)
}

func (s *Stream) reloadIfDue(ctx context.Context) {
	s.mu.Lock()
	loaded := s.loaded
	s.mu.Unlock()
	if s.now().Sub(loaded) < s.Reload {
		return
	}
	if err := s.LoadApexes(ctx); err != nil {
		s.Log.ErrorContext(ctx, "ct: reloading the apexes", "err", err)
	}
}

// LoadApexes reads the apexes again: a wildcard added or a program paused is
// followed within Reload.
func (s *Stream) LoadApexes(ctx context.Context) error {
	rows, err := s.Store.Q.CTApexes(ctx)
	if err != nil {
		return err
	}
	ix := Index{}
	watched := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ix.Add(Target{WildcardID: r.ID, ProgramID: r.ProgramID, Apex: r.Apex})
		watched = append(watched, r.ID)
	}
	// Counts still in memory for an apex that leaves would land on no row:
	// flushed first, they are dropped with it.
	s.Flush(ctx)
	if err := s.Store.Q.WatchCTApexes(ctx, sqlcgen.WatchCTApexesParams{Wildcards: watched, Now: s.now()}); err != nil {
		return err
	}
	if err := s.Store.Q.UnwatchCTApexes(ctx, watched); err != nil {
		return err
	}
	s.mu.Lock()
	s.index, s.loaded = ix, s.now()
	s.mu.Unlock()
	return nil
}

// claim writes one name for the program of one wildcard, unless the guards
// hold it back.
func (s *Stream) claim(ctx context.Context, t Target, name string, cert Certificate) error {
	program := t.ProgramID
	key := "p|" + program.String() + "|" + name
	if !s.admit(t, key) {
		return nil
	}
	what, err := s.writeName(ctx, program, name, cert)
	s.done(program, key, err == nil)
	if err != nil {
		return err
	}
	switch what {
	case known:
		s.giveBack(program)
	case created, revived:
		s.mu.Lock()
		if what == revived {
			s.counts.revived++
		} else {
			s.counts.created++
		}
		s.mu.Unlock()
		s.Log.InfoContext(ctx, "ct: candidate", "name", name, "program", program, "revived", what == revived)
	case excluded: // stored, so it keeps its place
	}
	return nil
}

// written is what a name from a certificate did to the inventory.
type written int

const (
	known    written = iota // already there, or not a name to keep: nothing gained
	excluded                // new, kept out of scope and never probed
	created                 // new, in the CT lane
	revived                 // archived until now, in the CT lane
)

// writeName writes one name in its own transaction.
func (s *Stream) writeName(ctx context.Context, program uuid.UUID, name string, cert Certificate) (written, error) {
	kind, key := inventory.HostAsset(name)
	if kind != inventory.KindFQDN {
		return known, nil
	}
	tx, err := s.Store.Pool.Begin(ctx)
	if err != nil {
		return known, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := s.Store.Q.WithTx(tx)
	now := s.now()
	// Read with the name, not with the apexes: an exclusion written since they
	// were loaded must hold, and so must a pause.
	p, err := q.GetProgram(ctx, program)
	if err != nil {
		return known, err
	}
	if p.State != "active" {
		return known, nil
	}
	classifier, _, err := inventory.Rules(ctx, q, program)
	if err != nil {
		return known, err
	}
	w := &inventory.Writer{Q: q, ProgramID: program, Classifier: classifier, Now: now, ProgramActive: true}
	wr, err := w.Upsert(ctx, inventory.Asset{
		Kind: kind, Key: key, Host: key, Source: "certstream", Lifecycle: "candidate",
		Path: []map[string]any{{"step": "certificate", "issuer": cert.Issuer, "log": cert.Log, "seen": cert.Seen}},
	})
	if err != nil {
		return known, err
	}
	what, err := enterLane(ctx, q, w, wr)
	if err != nil {
		return known, err
	}
	return what, tx.Commit(ctx)
}

// enterLane puts a name just written in the CT lane, when it is in scope and
// new, or archived until now.
func enterLane(ctx context.Context, q *sqlcgen.Queries, w *inventory.Writer, wr inventory.Written) (written, error) {
	if wr.Scope != "in_scope" {
		if wr.New {
			return excluded, nil
		}
		return known, nil
	}
	what := created
	if !wr.New {
		cur, err := q.GetAssetCurrent(ctx, wr.ID)
		if err != nil {
			return known, err
		}
		// Known and alive: the unique key absorbs it. Archived: a new
		// certificate is the strongest sign it is coming back.
		if cur.Lifecycle != "archived" {
			return known, nil
		}
		if err := w.SetLifecycle(ctx, wr.ID, "candidate"); err != nil {
			return known, err
		}
		what = revived
	}
	_, err := q.EnterCTLane(ctx, sqlcgen.EnterCTLaneParams{AssetID: wr.ID, Now: w.Now})
	return what, err
}
