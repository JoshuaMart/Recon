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
	"github.com/JoshuaMart/recon/internal/scope"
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

func inLane(t *testing.T, f *fixture, key string) bool {
	t.Helper()
	var lane bool
	if err := f.st.Pool.QueryRow(context.Background(), `SELECT ct_lane FROM asset_current WHERE key = $1`, key).Scan(&lane); err != nil {
		return false
	}
	return lane
}

func TestCertificateNamesEnterTheLane(t *testing.T) {
	ctx := context.Background()
	f := setup(t)
	c := &manualClock{t: time.Date(2026, 10, 2, 12, 0, 0, 0, time.UTC)}
	s := stream(t, f, c, 2)

	if err := s.Handle(ctx, certificate("staging.example.com", "*.example.com", "admin.example.com", "example.com.evil.net", "other.org")); err != nil {
		t.Fatal(err)
	}
	got := current(t, f.st, f.program.ID, "fqdn", "staging.example.com")
	if got.Lifecycle != "candidate" || !inLane(t, f, "staging.example.com") || got.NextResolveAt == nil || !got.NextResolveAt.Equal(c.now()) {
		t.Fatalf("staging = %+v, want a candidate in the lane, resolve due now", got)
	}
	// Excluded by a local rule: kept out of scope, never probed.
	if inLane(t, f, "admin.example.com") {
		t.Error("an excluded name entered the lane")
	}
	var n int
	_ = f.st.Pool.QueryRow(ctx, `SELECT count(*) FROM asset WHERE key LIKE '%evil.net' OR key = 'other.org'`).Scan(&n)
	if n != 0 {
		t.Errorf("%d names outside every wildcard were created", n)
	}
	// The same wildcard name in another log is the same certificate.
	if err := s.Handle(ctx, certificate("*.example.com")); err != nil {
		t.Fatal(err)
	}
	s.Flush(ctx)
	var names, wildcards int64
	var lastName *time.Time
	if err := f.st.Pool.QueryRow(ctx, `SELECT names, wildcards, last_name_at FROM ct_apex WHERE wildcard_id = $1`, f.wildcard).Scan(&names, &wildcards, &lastName); err != nil {
		t.Fatal(err)
	}
	// staging and admin (excluded, but a name CT brought) are names; the
	// wildcard certificate counted once whatever the logs.
	if names != 2 || wildcards != 1 || lastName == nil {
		t.Errorf("apex coverage = %d names, %d wildcards, last %v; want 2, 1, set", names, wildcards, lastName)
	}
	var source, step string
	_ = f.st.Pool.QueryRow(ctx, `SELECT discovery_source, discovery_path->0->>'step' FROM asset WHERE key = 'staging.example.com'`).Scan(&source, &step)
	if source != "certstream" || step != "certificate" {
		t.Errorf("lineage = %s %s", source, step)
	}

	// The ceiling: two names this hour for the program, the third counted.
	if err := s.Handle(ctx, certificate("a.example.com", "b.example.com")); err != nil {
		t.Fatal(err)
	}
	if inLane(t, f, "b.example.com") {
		t.Error("the hourly ceiling let a third name in")
	}
	c.set(c.now().Add(time.Hour))
	if err := s.Handle(ctx, certificate("a.example.com", "b.example.com")); err != nil {
		t.Fatal(err)
	}
	if !inLane(t, f, "a.example.com") || !inLane(t, f, "b.example.com") {
		t.Error("the next hour refused a name")
	}

	// Archived, a new certificate revives it; alive, it is left alone.
	if tag, err := f.st.Pool.Exec(ctx, `UPDATE asset_current SET lifecycle = 'archived', ct_lane = false, next_resolve_at = NULL WHERE key = 'a.example.com'`); err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("archiving a: %v %v", tag, err)
	}
	if _, err := f.st.Pool.Exec(ctx, `UPDATE asset_current SET lifecycle = 'active', ct_lane = false, next_resolve_at = NULL WHERE key = 'b.example.com'`); err != nil {
		t.Fatal(err)
	}
	// Past the cache's TTL, the same stream looks at both again.
	c.set(c.now().Add(3 * time.Hour))
	if err := s.Handle(ctx, certificate("a.example.com", "b.example.com")); err != nil {
		t.Fatal(err)
	}
	if got := current(t, f.st, f.program.ID, "fqdn", "a.example.com"); got.Lifecycle != "candidate" || !inLane(t, f, "a.example.com") {
		t.Errorf("an archived name with a new certificate = %s, lane %v", got.Lifecycle, inLane(t, f, "a.example.com"))
	}
	if inLane(t, f, "b.example.com") {
		t.Error("an active name re-entered the lane")
	}
}

// The renewals of a known perimeter do not use up the hour of a new name, and
// an exclusion holds as soon as it is written, before the next reload.
func TestKnownNamesAndNewRulesOnTheFeed(t *testing.T) {
	ctx := context.Background()
	f := setup(t)
	c := &manualClock{t: time.Date(2026, 10, 2, 12, 0, 0, 0, time.UTC)}
	s := stream(t, f, c, 1)
	if err := s.Handle(ctx, certificate("a.example.com")); err != nil {
		t.Fatal(err)
	}
	// Three hours on, past the cache: a is known, so new.example.com comes in.
	c.set(c.now().Add(3 * time.Hour))
	if err := s.Handle(ctx, certificate("a.example.com", "new.example.com")); err != nil {
		t.Fatal(err)
	}
	if !inLane(t, f, "new.example.com") {
		t.Error("a renewal took the place of a new name")
	}

	if _, err := scope.OpenRule(ctx, f.st.Q, f.program.ID, scope.Rule{Kind: scope.Exclude, Matcher: scope.FQDN, Pattern: "late.example.com"}, "local", nil, c.now()); err != nil {
		t.Fatal(err)
	}
	c.set(c.now().Add(time.Hour))
	if err := s.Handle(ctx, certificate("late.example.com")); err != nil {
		t.Fatal(err)
	}
	if got := current(t, f.st, f.program.ID, "fqdn", "late.example.com"); got.ScopeStatus != "out_of_scope" || inLane(t, f, "late.example.com") {
		t.Errorf("a name excluded since the last reload = %s, lane %v", got.ScopeStatus, inLane(t, f, "late.example.com"))
	}

	if _, err := f.st.Pool.Exec(ctx, `UPDATE program SET state = 'paused' WHERE id = $1`, f.program.ID); err != nil {
		t.Fatal(err)
	}
	c.set(c.now().Add(time.Hour))
	if err := s.Handle(ctx, certificate("paused.example.com")); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = f.st.Pool.QueryRow(ctx, `SELECT count(*) FROM asset WHERE key = 'paused.example.com'`).Scan(&n)
	if n != 0 {
		t.Error("a paused program gained a name before the next reload")
	}
}

// A full cut short before a host leaves it in the lane: with verification off
// nothing else would ever scan its ports.
func TestAnUnreachedHostStaysInTheLane(t *testing.T) {
	ctx := context.Background()
	f := setup(t)
	c := &manualClock{t: time.Date(2026, 10, 2, 12, 0, 0, 0, time.UTC)}
	w := &world{host: func(name string) ingest.Host { h := live(); h.Host = name; return h }}
	f.sched = laneScheduler(f, w, c)
	if err := stream(t, f, c, 10).Handle(ctx, certificate("new.example.com")); err != nil {
		t.Fatal(err)
	}
	step := func() {
		t.Helper()
		cur := current(t, f.st, f.program.ID, "fqdn", "new.example.com")
		due := cur.NextResolveAt
		if cur.NextFullAt != nil {
			due = cur.NextFullAt
		}
		c.set(due.Add(time.Second))
		if err := f.sched.Pass(ctx); err != nil {
			t.Fatal(err)
		}
		waitIdle(t, f)
	}
	step() // resolve: active, its full due
	w.mu.Lock()
	reached := w.host
	w.host = func(n string) ingest.Host { return ingest.Host{Host: n, Status: "discovered"} }
	w.mu.Unlock()
	step()
	if !inLane(t, f, "new.example.com") {
		t.Fatal("a host its full never reached left the lane")
	}
	w.mu.Lock()
	w.host = reached
	w.mu.Unlock()
	step()
	if inLane(t, f, "new.example.com") {
		t.Error("a host measured by its full stayed in the lane")
	}
	ns, err := f.st.Q.RecentNotifications(ctx)
	if err != nil || len(ns) != 1 || ns[0].Link == nil || !strings.Contains(*ns[0].Link, "view=hosts") {
		t.Errorf("notifications = %+v %v, want one whose link opens the hosts: a service never has the source certstream", ns, err)
	}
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
	f := setup(t)
	w := &world{host: func(name string) ingest.Host { h := live(); h.Host = name; return h }}
	c := &manualClock{t: time.Date(2026, 10, 2, 12, 0, 0, 0, time.UTC)}
	f.sched = laneScheduler(f, w, c)
	// A host of the inventory, due for verification: off, it must stay put.
	if _, err := f.st.Pool.Exec(ctx, `INSERT INTO asset (program_id, kind, key, host, discovery_source, scope_status, first_seen, last_seen)
		VALUES ($1, 'fqdn', 'old.example.com', 'old.example.com', 'manual', 'in_scope', now(), now())`, f.program.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.st.Pool.Exec(ctx, `INSERT INTO asset_current (asset_id, program_id, kind, key, host, scope_status, lifecycle, first_seen, last_seen, lifecycle_since, next_resolve_at)
		SELECT id, program_id, kind, key, host, scope_status, 'candidate', now(), now(), now(), $1 FROM asset WHERE key = 'old.example.com'`, c.now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := stream(t, f, c, 10).Handle(ctx, certificate("new.example.com")); err != nil {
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

	for range 2 {
		cur := current(t, f.st, f.program.ID, "fqdn", "new.example.com")
		due := cur.NextResolveAt
		if cur.NextFullAt != nil {
			due = cur.NextFullAt
		}
		if due == nil {
			t.Fatalf("new.example.com has no due date: %+v", cur)
		}
		c.set(due.Add(time.Second))
		if err := f.sched.Pass(ctx); err != nil {
			t.Fatal(err)
		}
		waitIdle(t, f)
	}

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
}

func TestAWildcardOffTheFeedIsNotWatched(t *testing.T) {
	ctx := context.Background()
	f := setup(t)
	c := &manualClock{t: time.Date(2026, 10, 2, 12, 0, 0, 0, time.UTC)}
	if _, err := f.st.Pool.Exec(ctx, `UPDATE wildcard SET ct_watch = false WHERE id = $1`, f.wildcard); err != nil {
		t.Fatal(err)
	}
	s := stream(t, f, c, 10)

	if err := s.Handle(ctx, certificate("staging.example.com")); err != nil {
		t.Fatal(err)
	}
	s.Flush(ctx)
	var n int
	_ = f.st.Pool.QueryRow(ctx, `SELECT count(*) FROM asset WHERE key = 'staging.example.com'`).Scan(&n)
	if n != 0 {
		t.Error("a name under a wildcard off the feed was created")
	}
	_ = f.st.Pool.QueryRow(ctx, `SELECT count(*) FROM ct_apex WHERE wildcard_id = $1`, f.wildcard).Scan(&n)
	if n != 0 {
		t.Error("a wildcard off the feed is still counted as watched")
	}

	// Back on: the next load watches it again.
	if _, err := f.st.Pool.Exec(ctx, `UPDATE wildcard SET ct_watch = true WHERE id = $1`, f.wildcard); err != nil {
		t.Fatal(err)
	}
	if err := s.LoadApexes(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.Handle(ctx, certificate("staging.example.com")); err != nil {
		t.Fatal(err)
	}
	if !inLane(t, f, "staging.example.com") {
		t.Error("a wildcard back on the feed did not bring its name")
	}
}
