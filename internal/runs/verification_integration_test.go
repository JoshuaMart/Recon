//go:build integration

package runs_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JoshuaMart/recon/internal/ingest"
	"github.com/JoshuaMart/recon/internal/runs"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// world answers runs: a recon gets the fixture, a verification gets one host
// per target in the shape the test sets.
type world struct {
	mu     sync.Mutex
	recon  []byte
	host   func(name string) ingest.Host
	stages []string
	asked  []runs.Request
	cut    bool // the runs end at their deadline
}

// requests are the verifications asked so far.
func (w *world) requests() []runs.Request {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.asked)
}

func (w *world) Run(_ context.Context, req runs.Request) ([]byte, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if req.Domain != "" {
		return w.recon, nil
	}
	w.stages = append(w.stages, req.Stages)
	w.asked = append(w.asked, req)
	rep := ingest.Report{SchemaVersion: "1.1", Run: ingest.RunMeta{Input: "targets", Completed: !w.cut, TruncatedByTimeout: w.cut, Version: "1.2.3"}}
	for _, t := range req.Targets {
		h := w.host(t)
		if req.Stages == "resolve" {
			h.Scan, h.Ports = nil, nil
		}
		rep.Hosts = append(rep.Hosts, h)
	}
	return json.Marshal(rep)
}

type manualClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *manualClock) now() time.Time  { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *manualClock) set(t time.Time) { c.mu.Lock(); c.t = t; c.mu.Unlock() }

func live() ingest.Host {
	return ingest.Host{
		Host: "db.example.com", Status: "live", Addresses: []string{"10.1.2.3"},
		Scan: &ingest.Scan{Scanned: 32, Open: 2, Refused: 30},
		Ports: []ingest.Port{
			{Port: 5432, Protocol: "tcp", State: "open"},
			{Port: 8080, Protocol: "tcp", State: "open", HTTP: &ingest.HTTP{Scheme: "http", StatusCode: 200, Title: "Admin"}},
		},
	}
}

// verifyFixture runs the recon once, then hands over to verification with only
// db.example.com in scope of the passes.
func verifyFixture(t *testing.T, w *world) (*fixture, *manualClock) {
	t.Helper()
	ctx := context.Background()
	f := setup(t, readFixture(t))
	w.recon = readFixture(t)
	c := &manualClock{t: time.Date(2026, 10, 2, 0, 0, 0, 0, time.UTC)}
	f.sched = &runs.Scheduler{
		Store: f.st, Runner: w, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Slots: 1, Timeout: 30 * time.Minute, Ports: []int{5432, 8080}, Tick: time.Hour, Now: c.now,
		Verification: true, Batch: 100, ArchiveAfter: 30 * 24 * time.Hour, Rand: func() float64 { return 0.5 },
	}
	f.recon(t)
	// Every other host off the schedule: the test follows one.
	if _, err := f.st.Pool.Exec(ctx, `UPDATE asset_current SET next_resolve_at = NULL, next_full_at = NULL WHERE key <> 'db.example.com'`); err != nil {
		t.Fatal(err)
	}
	return f, c
}

// pass moves the clock to the host's next due date, runs the verification it
// triggers, and returns the lifecycle of the host and of its HTTP service on
// 8080. The 5432 port speaks no HTTP: that service stays a candidate.
func pass(t *testing.T, f *fixture, c *manualClock) (host, svc string, at time.Time) {
	t.Helper()
	ctx := context.Background()
	cur := current(t, f.st, f.program.ID, "fqdn", "db.example.com")
	due := cur.NextFullAt
	if cur.NextResolveAt != nil && (due == nil || cur.NextResolveAt.Before(*due)) {
		due = cur.NextResolveAt
	}
	if due == nil {
		t.Fatal("db.example.com has no due date")
	}
	c.set(due.Add(time.Second))
	if err := f.sched.Pass(ctx); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, f)
	return current(t, f.st, f.program.ID, "fqdn", "db.example.com").Lifecycle,
		serviceState(t, f), *due
}

func serviceState(t *testing.T, f *fixture) string {
	t.Helper()
	var s string
	err := f.st.Pool.QueryRow(context.Background(),
		`SELECT lifecycle FROM asset_current WHERE key = 'db.example.com:8080/tcp'`).Scan(&s)
	if err != nil {
		return "none"
	}
	return s
}

func waitIdle(t *testing.T, f *fixture) {
	t.Helper()
	for range 600 {
		n, err := f.st.Q.CountRunning(context.Background(), "serve")
		if err != nil {
			t.Fatal(err)
		}
		var queued int
		_ = f.st.Pool.QueryRow(context.Background(), "SELECT count(*) FROM run WHERE state = 'queued'").Scan(&queued)
		if n == 0 && queued == 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("runs did not settle")
}

// answerWith changes what the targets of the next verifications answer.
func (w *world) answerWith(host func(name string) ingest.Host) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.host = host
}

func nxdomainHost(name string) ingest.Host {
	return ingest.Host{Host: name, Status: "dead", Reason: "nxdomain"}
}

// serviceUp runs healthy passes until a full has seen the service on 8080. What
// becomes of a service says nothing when it was never there.
func serviceUp(t *testing.T, f *fixture, c *manualClock) {
	t.Helper()
	for range 4 {
		host, svc, _ := pass(t, f, c)
		if host != "active" {
			t.Fatalf("a healthy host is %s", host)
		}
		if svc == "active" {
			return
		}
	}
	t.Fatalf("8080 = %s after healthy passes", serviceState(t, f))
}

// lastVerification is the verification queued last. The fixture's recon is queued
// at the real time, which may be later than the clock of the passes.
func lastVerification(t *testing.T, f *fixture) sqlcgen.Run {
	t.Helper()
	ctx := context.Background()
	var id uuid.UUID
	if err := f.st.Pool.QueryRow(ctx, `SELECT id FROM run WHERE kind = 'verification' ORDER BY queued_at DESC LIMIT 1`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	r, err := f.st.Q.GetRun(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func dueOf(t *testing.T, f *fixture, key string) (resolve, full *time.Time) {
	t.Helper()
	cur := current(t, f.st, f.program.ID, "fqdn", key)
	return cur.NextResolveAt, cur.NextFullAt
}

func TestVerificationStaysInItsTargets(t *testing.T) {
	ctx := context.Background()
	w := &world{host: func(string) ingest.Host {
		h := live()
		h.Host = "intruder.example.com"
		return h
	}}
	f, c := verifyFixture(t, w)
	pass(t, f, c)
	var n int
	if err := f.st.Pool.QueryRow(ctx, "SELECT count(*) FROM asset WHERE key = 'intruder.example.com'").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Error("a verification created a host that was not one of its targets")
	}
	if s := summary(t, lastVerification(t, f)); s.OutsidePerimeter != 1 {
		t.Errorf("summary = %+v", s)
	}
}

// A resolve pass has no sweep, so it knows no CDN; and an answer is a sighting.
func TestAResolvePassKeepsTheCDNAndSeesTheHost(t *testing.T) {
	w := &world{host: func(string) ingest.Host {
		h := live()
		h.CDN = []ingest.CDN{{Name: "cloudflare", Type: "cdn"}}
		return h
	}}
	f, c := verifyFixture(t, w)
	for range 5 {
		_, _, at := pass(t, f, c)
		cur := current(t, f.st, f.program.ID, "fqdn", "db.example.com")
		if !cur.LastSeen.After(at) {
			t.Fatalf("%v: a host that answered at %s was last seen at %s", w.stages, at, cur.LastSeen)
		}
		if w.stages[len(w.stages)-1] == "resolve" && slices.Contains(w.stages, "full") && (cur.Cdn == nil || *cur.Cdn != "cloudflare") {
			t.Fatalf("%v: the resolve erased the CDN", w.stages)
		}
	}
	if !slices.Contains(w.stages, "full") || w.stages[len(w.stages)-1] != "resolve" {
		t.Fatalf("stages = %v: the case needs a resolve after a full", w.stages)
	}
	seen := current(t, f.st, f.program.ID, "fqdn", "db.example.com").LastSeen
	w.answerWith(nxdomainHost)
	pass(t, f, c)
	if got := current(t, f.st, f.program.ID, "fqdn", "db.example.com").LastSeen; !got.Equal(seen) {
		t.Errorf("a name that is gone was seen at %s", got)
	}
}
