//go:build integration

package runs_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JoshuaMart/recon/internal/ingest"
	"github.com/JoshuaMart/recon/internal/runs"
	"github.com/JoshuaMart/recon/internal/scope"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// queueRecon queues a recon on the fixture's wildcard, not started yet.
func (f *fixture) queueRecon(t *testing.T) uuid.UUID {
	t.Helper()
	r, queued, reason, err := runs.EnqueueRecon(context.Background(), f.st.Q, f.wildcard, "user", time.Now().UTC())
	if err != nil || !queued {
		t.Fatalf("enqueue: %v %s", err, reason)
	}
	return r.ID
}

func (f *fixture) pass(t *testing.T) {
	t.Helper()
	if err := f.sched.Pass(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) run(t *testing.T, id uuid.UUID) sqlcgen.Run {
	t.Helper()
	r, err := f.st.Q.GetRun(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func (f *fixture) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := f.st.Pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func (f *fixture) exclude(t *testing.T, host string) {
	t.Helper()
	rule := scope.Rule{Kind: scope.Exclude, Matcher: scope.FQDN, Pattern: host}
	if _, err := scope.OpenRule(context.Background(), f.st.Q, f.program.ID, rule, "local", nil, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
}

// titles are the messages recorded so far, the last one first.
func (f *fixture) titles(t *testing.T) []string {
	t.Helper()
	ns, err := f.st.Q.RecentNotifications(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(ns))
	for _, n := range ns {
		out = append(out, n.Title)
	}
	return out
}

func eventually(t *testing.T, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if done() {
			return
		}
	}
	t.Fatalf("never happened: %s", what)
}

// heldRunner keeps its caller until it is released, or its call cancelled.
type heldRunner struct {
	entered chan struct{}
	release chan error
}

func holdRunner(f *fixture) *heldRunner {
	h := &heldRunner{entered: make(chan struct{}, 1), release: make(chan error, 1)}
	f.sched.Runner = h
	return h
}

func (h *heldRunner) Run(ctx context.Context, _ runs.Request) ([]byte, error) {
	h.entered <- struct{}{}
	select {
	case err := <-h.release:
		return nil, err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestABusyRunnerPutsTheRunBackInTheQueue(t *testing.T) {
	f := setup(t, readFixture(t))
	f.runner.err = runs.ErrBusy
	id := f.queueRecon(t)
	f.pass(t)
	eventually(t, "the runner's answer recorded", func() bool {
		return len(f.runner.calls()) == 1 && f.run(t, id).State != "running"
	})
	if r := f.run(t, id); r.State != "queued" || r.StartedAt != nil || r.Deadline != nil || r.Error != nil {
		t.Errorf("run = %+v, want it queued as if it never started", r)
	}
	f.runner.mu.Lock()
	f.runner.err = nil
	f.runner.mu.Unlock()
	f.pass(t)
	waitIdle(t, f)
	if r := f.run(t, id); r.State != "succeeded" {
		t.Errorf("run = %s once the runner is free", r.State)
	}
}

func TestAReconIsRefusedWithAReason(t *testing.T) {
	for _, tc := range []struct{ name, sql, reason string }{
		{"one already queued", `INSERT INTO run (program_id, kind, stage, wildcard_id, trigger, queued_at) SELECT program_id, 'recon', 'full', id, 'user', now() FROM wildcard`, "a recon is already queued or running on this wildcard"},
		{"its rule closed", `UPDATE scope_rule SET valid_to = now() WHERE kind = 'include'`, "the wildcard's rule is closed"},
		{"its program paused", `UPDATE program SET state = 'paused'`, "the program is paused"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := setup(t)
			f.exec(t, tc.sql)
			_, queued, reason, err := runs.EnqueueRecon(context.Background(), f.st.Q, f.wildcard, "user", time.Now().UTC())
			if err != nil || queued || reason != tc.reason {
				t.Errorf("queued %v, reason %q, %v; want %q", queued, reason, err, tc.reason)
			}
		})
	}
}

// The rules are read when a run starts, not when it was queued: what was
// taken out of scope meanwhile gets no traffic.
func TestAReconWhoseRuleClosedDoesNotStart(t *testing.T) {
	f := setup(t, readFixture(t))
	id := f.queueRecon(t)
	f.exec(t, `UPDATE scope_rule SET valid_to = now() WHERE kind = 'include'`)
	f.pass(t)
	waitIdle(t, f)
	if r := f.run(t, id); r.State != "failed" || r.Error == nil || !strings.Contains(*r.Error, "rule was closed") {
		t.Errorf("run = %s %v", r.State, r.Error)
	}
	if calls := f.runner.calls(); len(calls) != 0 {
		t.Errorf("the runner was sent %+v", calls)
	}
}

func TestAVerificationCarriesTheExclusionsOfItsStart(t *testing.T) {
	f := setup(t, readFixture(t))
	if _, err := f.st.Q.EnqueueVerification(context.Background(), sqlcgen.EnqueueVerificationParams{
		ProgramID: f.program.ID, Stage: "resolve", Targets: []string{"a.example.com", "late.example.com"}, Now: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	f.exclude(t, "late.example.com")
	f.pass(t)
	waitIdle(t, f)
	calls := f.runner.calls()
	if len(calls) != 1 {
		t.Fatalf("%d calls, want 1", len(calls))
	}
	req := calls[0]
	if req.Domain != "" || req.Stages != "resolve" || !slices.Equal(req.Targets, []string{"a.example.com", "late.example.com"}) {
		t.Errorf("request = %+v", req)
	}
	if !slices.Equal(req.Exclude, []string{"*.dev.example.com", "admin.example.com", "dev.example.com", "late.example.com"}) {
		t.Errorf("exclusions = %v", req.Exclude)
	}
}

// A paused program starts nothing: its recon waits for it.
func TestAReconWaitsForItsPausedProgram(t *testing.T) {
	f := setup(t, readFixture(t))
	id := f.queueRecon(t)
	f.exec(t, `UPDATE program SET state = 'paused'`)
	f.pass(t)
	if r := f.run(t, id); r.State != "queued" {
		t.Fatalf("run = %s while its program is paused", r.State)
	}
	f.exec(t, `UPDATE program SET state = 'active'`)
	f.pass(t)
	waitIdle(t, f)
	if r := f.run(t, id); r.State != "succeeded" {
		t.Errorf("run = %s once its program is active", r.State)
	}
}

// A name from a certificate is worth minutes: it does not wait for a recon
// queued before it.
func TestACandidateGoesAheadOfTheQueue(t *testing.T) {
	f := setup(t, readFixture(t))
	f.queueRecon(t)
	if _, err := f.st.Q.EnqueueCandidate(context.Background(), sqlcgen.EnqueueCandidateParams{
		ProgramID: f.program.ID, Stage: "resolve", Targets: []string{"new.example.com"}, Now: time.Now().UTC().Add(time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	f.pass(t)
	eventually(t, "a run started", func() bool { return len(f.runner.calls()) > 0 })
	if first := f.runner.calls()[0]; !slices.Equal(first.Targets, []string{"new.example.com"}) {
		t.Errorf("the first run = %+v, want the candidate", first)
	}
}

// The runner is down: the names stay due, and the same run must not be queued
// again at each pass.
func TestAProgramWaitsAfterAFailedCandidateRun(t *testing.T) {
	f, _, c := laneSetup(t, func(string) ingest.Host { return live() })
	f.runner.err = errors.New("connection refused")
	f.sched.Runner = f.runner
	at := func(after time.Duration) int {
		t.Helper()
		c.set(time.Date(2026, 10, 2, 12, 1, 0, 0, time.UTC).Add(after))
		f.pass(t)
		waitIdle(t, f)
		return len(f.runner.calls())
	}
	// A minute after the first failure, two after the second.
	for _, step := range []struct {
		after time.Duration
		calls int
	}{{0, 1}, {59 * time.Second, 1}, {time.Minute, 2}, {179 * time.Second, 2}, {3 * time.Minute, 3}} {
		if n := at(step.after); n != step.calls {
			t.Fatalf("%d runs %s after the first, want %d", n, step.after, step.calls)
		}
	}
}

func TestFailedRunLeavesTheWildcard(t *testing.T) {
	f := setup(t, readFixture(t))
	f.runner.err = errors.New("boom")
	if r := f.recon(t); r.State != "failed" || r.Error == nil || *r.Error != "boom" {
		t.Fatalf("run = %s %v", r.State, r.Error)
	}
	w, err := f.st.Q.GetWildcard(context.Background(), f.wildcard)
	if err != nil || w.LastReconAt != nil {
		t.Errorf("last recon %v, %v: a failed recon must not move it", w.LastReconAt, err)
	}
	if got := f.titles(t); !slices.Equal(got, []string{"*.example.com failed: boom"}) {
		t.Errorf("a failed recon is announced too: %v", got)
	}
}

// The first ending wins: a runner that gives up after the deadline neither
// changes the run nor announces it again.
func TestARunEndsOnce(t *testing.T) {
	f := setup(t)
	h := holdRunner(f)
	id := f.queueRecon(t)
	f.pass(t)
	<-h.entered
	f.exec(t, `UPDATE run SET deadline = '2026-01-01'`)
	f.pass(t)
	if r := f.run(t, id); r.State != "timed_out" {
		t.Fatalf("run = %s past its deadline", r.State)
	}
	h.release <- errors.New("late")
	stopped, cancel := context.WithCancel(context.Background())
	cancel()
	f.sched.Loop(stopped) // waits for the runs in flight
	if r := f.run(t, id); r.State != "timed_out" || *r.Error != "deadline passed" {
		t.Errorf("run = %s %s, want it left timed out", r.State, *r.Error)
	}
	if got := f.titles(t); !slices.Equal(got, []string{"*.example.com timed out"}) {
		t.Errorf("messages = %v, want the time out alone", got)
	}
}

// Stopping Recon cancels the call to serve, never the write of its end: the
// run would stay running until a restart finds it.
func TestAShutdownRecordsTheEndOfARunOnServe(t *testing.T) {
	f := setup(t)
	h := holdRunner(f)
	id := f.queueRecon(t)
	ctx, shutDown := context.WithCancel(context.Background())
	defer shutDown()
	done := make(chan struct{})
	go func() { defer close(done); f.sched.Loop(ctx) }()
	<-h.entered
	shutDown()
	select {
	case <-done:
	case <-time.After(15 * time.Second):
		t.Fatal("the loop did not stop")
	}
	if r := f.run(t, id); r.State != "failed" {
		t.Errorf("run = %s once the loop returned, want failed", r.State)
	}
	if got := f.titles(t); !slices.Equal(got, []string{"*.example.com failed: context canceled"}) {
		t.Errorf("messages = %v", got)
	}
}

// A recon cut by a crash ends like any other: failed, and announced.
func TestRecoverAnnouncesAnInterruptedRecon(t *testing.T) {
	f := setup(t)
	id := f.queueRecon(t)
	f.exec(t, `UPDATE run SET state = 'running', runner = 'serve', started_at = now()`)
	if err := f.sched.Recover(context.Background()); err != nil {
		t.Fatal(err)
	}
	if r := f.run(t, id); r.State != "failed" {
		t.Errorf("run = %s", r.State)
	}
	if got := f.titles(t); !slices.Equal(got, []string{"*.example.com failed: interrupted by a restart"}) {
		t.Errorf("messages = %v", got)
	}
}
