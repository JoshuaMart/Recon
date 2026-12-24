//go:build integration

package runs_test

import (
	"context"
	"io"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/JoshuaMart/recon/internal/ct"
	"github.com/JoshuaMart/recon/internal/ingest"
	"github.com/JoshuaMart/recon/internal/runs"
)

func stream(t *testing.T, f *fixture, c *manualClock, perHour int) *ct.Stream {
	t.Helper()
	s := &ct.Stream{Store: f.st, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Now: c.now, MaxPerHour: perHour, Reload: time.Hour}
	if err := s.LoadApexes(context.Background()); err != nil {
		t.Fatal(err)
	}
	return s
}

func certificate(names ...string) ct.Certificate {
	return ct.Certificate{Names: names, Issuer: "Let's Encrypt YE2", Log: "Google Argon2027h1", Seen: time.Now()}
}

// inLane fails on a name that was never stored: out of the lane is not the
// same as unknown.
func inLane(t *testing.T, f *fixture, key string) bool {
	t.Helper()
	var lane bool
	if err := f.st.Pool.QueryRow(context.Background(), `SELECT ct_lane FROM asset_current WHERE key = $1`, key).Scan(&lane); err != nil {
		t.Fatalf("%s: %v", key, err)
	}
	return lane
}

// laneStep moves the clock to the next due date of new.example.com and lets
// the scheduler run what it brings.
func laneStep(t *testing.T, f *fixture, c *manualClock) {
	t.Helper()
	cur := current(t, f.st, f.program.ID, "fqdn", "new.example.com")
	due := cur.NextResolveAt
	if cur.NextFullAt != nil {
		due = cur.NextFullAt
	}
	if due == nil {
		t.Fatalf("new.example.com has no due date: %+v", cur)
	}
	c.set(due.Add(time.Second))
	if err := f.sched.Pass(context.Background()); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, f)
}

// laneSetup is new.example.com in the lane, verification off, and what w
// answers of it.
func laneSetup(t *testing.T, answer func(name string) ingest.Host) (*fixture, *world, *manualClock) {
	t.Helper()
	f := setup(t)
	c := &manualClock{t: time.Date(2026, 10, 2, 12, 0, 0, 0, time.UTC)}
	w := &world{host: answer}
	f.sched = laneScheduler(f, w, c)
	if err := stream(t, f, c, 10).Handle(context.Background(), certificate("new.example.com")); err != nil {
		t.Fatal(err)
	}
	return f, w, c
}

func liveHost(name string) ingest.Host { h := live(); h.Host = name; return h }

// A full cut short before a host leaves it in the lane: with verification off
// nothing else would ever scan its ports.
func TestAnUnreachedHostStaysInTheLane(t *testing.T) {
	f, w, c := laneSetup(t, liveHost)
	answer := func(host func(string) ingest.Host) {
		w.mu.Lock()
		defer w.mu.Unlock()
		w.host = host
	}
	laneStep(t, f, c) // resolve: active, its full due
	answer(func(n string) ingest.Host { return ingest.Host{Host: n, Status: "discovered"} })
	laneStep(t, f, c)
	if !inLane(t, f, "new.example.com") {
		t.Fatal("a host its full never reached left the lane")
	}
	answer(liveHost)
	laneStep(t, f, c)
	if inLane(t, f, "new.example.com") {
		t.Error("a host measured by its full stayed in the lane")
	}
}

// The lane holds what is still to probe: a name that never answered ends its
// curve archived, and out of it.
func TestANameThatNeverAnswersLeavesTheLane(t *testing.T) {
	f, _, c := laneSetup(t, func(n string) ingest.Host { return ingest.Host{Host: n, Status: "dead", Reason: "nxdomain"} })
	for range 60 {
		laneStep(t, f, c)
		if cur := current(t, f.st, f.program.ID, "fqdn", "new.example.com"); cur.Lifecycle == "archived" {
			if inLane(t, f, "new.example.com") {
				t.Error("an archived name stayed in the lane")
			}
			return
		}
		if !inLane(t, f, "new.example.com") {
			t.Fatal("a candidate left the lane before the end of its curve")
		}
	}
	t.Fatal("the candidate never reached the end of its curve")
}

func laneScheduler(f *fixture, w *world, c *manualClock) *runs.Scheduler {
	return &runs.Scheduler{
		Store: f.st, Runner: w, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Slots: 1, Timeout: 30 * time.Minute, Ports: []int{5432, 8080}, Tick: time.Hour, Now: c.now,
		Verification: false, Batch: 100, Rand: func() float64 { return 0.5 }, PublicURL: "http://recon.test",
	}
}

// With verification off, the lane still probes what a certificate brought:
// resolve, then full, then the notification, then the host leaves the lane.
func TestTheLaneRunsWithVerificationOff(t *testing.T) {
	ctx := context.Background()
	f, w, c := laneSetup(t, liveHost)
	// A host of the inventory, due for verification: off, it must stay put.
	if _, err := f.st.Pool.Exec(ctx, `INSERT INTO asset (program_id, kind, key, host, discovery_source, scope_status, first_seen, last_seen)
		VALUES ($1, 'fqdn', 'old.example.com', 'old.example.com', 'manual', 'in_scope', now(), now())`, f.program.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.st.Pool.Exec(ctx, `INSERT INTO asset_current (asset_id, program_id, kind, key, host, scope_status, lifecycle, first_seen, last_seen, lifecycle_since, next_resolve_at)
		SELECT id, program_id, kind, key, host, scope_status, 'candidate', now(), now(), now(), $1 FROM asset WHERE key = 'old.example.com'`, c.now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	// A service left from an earlier life of the name: answering then, not
	// in this run, so not a name serving HTTP now.
	if _, err := f.st.Pool.Exec(ctx, `INSERT INTO asset (program_id, kind, key, host, port, parent_asset_id, discovery_source, scope_status, first_seen, last_seen)
		SELECT program_id, 'service', 'new.example.com:9443/tcp', host, 9443, id, 'fastrecon', 'in_scope', '2026-01-01', '2026-01-01' FROM asset WHERE key = 'new.example.com'`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.st.Pool.Exec(ctx, `INSERT INTO asset_current (asset_id, program_id, kind, key, host, port, scope_status, lifecycle, first_seen, last_seen, lifecycle_since, http_state, status_code)
		SELECT id, program_id, kind, key, host, port, scope_status, 'inactive', first_seen, last_seen, first_seen, 'responding', 200 FROM asset WHERE key = 'new.example.com:9443/tcp'`); err != nil {
		t.Fatal(err)
	}

	laneStep(t, f, c)
	laneStep(t, f, c)

	if !slices.Equal(w.stages, []string{"resolve", "full"}) {
		t.Fatalf("stages = %v, want resolve then full", w.stages)
	}
	var verifications, candidates int
	_ = f.st.Pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE kind = 'verification'), count(*) FILTER (WHERE kind = 'candidate') FROM run`).Scan(&verifications, &candidates)
	if verifications != 0 || candidates != 2 {
		t.Fatalf("runs: %d verifications, %d candidates; want 0 and 2", verifications, candidates)
	}
	if got := current(t, f.st, f.program.ID, "fqdn", "new.example.com"); got.Lifecycle != "active" || inLane(t, f, "new.example.com") {
		t.Fatalf("after its full: %s, lane %v; want active, out of the lane", got.Lifecycle, inLane(t, f, "new.example.com"))
	}
	ns, err := f.st.Q.RecentNotifications(ctx)
	if err != nil || len(ns) != 1 || ns[0].Kind != "ct_live" || ns[0].Title != "Example" || ns[0].Total != 1 ||
		!slices.Contains(ns[0].Items, "new.example.com:8080 · 200 · Admin") {
		t.Fatalf("notifications = %+v %v", ns, err)
	}
	// A service never has the source certstream: the link opens the hosts.
	if ns[0].Link == nil || !strings.Contains(*ns[0].Link, "view=hosts") {
		t.Errorf("link = %v", ns[0].Link)
	}
}
