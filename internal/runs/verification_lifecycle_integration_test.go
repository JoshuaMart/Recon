//go:build integration

package runs_test

import (
	"context"
	"testing"
	"time"

	"github.com/JoshuaMart/recon/internal/ingest"
)

// The state machine of internal/lifecycle, over real passes: its counters are kept
// between them, and the services follow.
func TestAHostTakenDownDiesWithItsServices(t *testing.T) {
	w := &world{host: func(string) ingest.Host { return live() }}
	f, c := verifyFixture(t, w)

	serviceUp(t, f, c)

	// The host is taken down: the name stays, every port refuses.
	w.answerWith(func(string) ingest.Host {
		h := live()
		h.Scan, h.Ports = &ingest.Scan{Scanned: 32, Refused: 32}, nil
		return h
	})

	// Resolve passes still answer, so the host stays active until a full sees
	// the refusals; from then on it may only flap, then die.
	var states []string
	var firstFail, inactiveAt time.Time
	for range 16 {
		host, svc, at := pass(t, f, c)
		states = append(states, host+"/"+svc)
		switch {
		case host == "inactive":
			inactiveAt = at
		case host == "flapping" && firstFail.IsZero():
			firstFail = at
		case host == "active" && !firstFail.IsZero():
			t.Fatalf("a host still down went back to active: %v", states)
		}
		if !inactiveAt.IsZero() {
			break
		}
	}
	if inactiveAt.IsZero() {
		t.Fatalf("never inactive: %v", states)
	}
	if inactiveAt.Sub(firstFail) < 24*time.Hour {
		t.Errorf("inactive %s after the first failure: the 24 h floor did not hold (%v)", inactiveAt.Sub(firstFail), states)
	}
	if got := states[len(states)-1]; got != "inactive/inactive" {
		t.Errorf("the service whose port is refused must die with its host, got %s", got)
	}
	// Once failing, the tcp layer is re-measured on full.
	if last := w.stages[len(w.stages)-1]; last != "full" {
		t.Errorf("a failing tcp layer is re-measured on full, saw %v", w.stages)
	}

	// It comes back: one success.
	w.answerWith(func(string) ingest.Host { return live() })
	if host, svc, _ := pass(t, f, c); host != "active" || svc != "active" {
		t.Errorf("back up: host %s, service %s", host, svc)
	}
}

// A firewall starts dropping: nothing is refused, nothing answers.
func TestAFilteredHostStaysActiveWithItsServices(t *testing.T) {
	w := &world{host: func(string) ingest.Host { return live() }}
	f, c := verifyFixture(t, w)
	serviceUp(t, f, c)

	w.answerWith(func(string) ingest.Host {
		h := live()
		h.Scan, h.Ports = &ingest.Scan{Scanned: 32, Filtered: 32}, nil
		return h
	})
	w.stages = nil
	for i := range 12 {
		if host, svc, _ := pass(t, f, c); host != "active" || svc != "active" {
			t.Fatalf("pass %d: host %s, service %s: a timeout is not informative", i, host, svc)
		}
	}
	fulls := 0
	for _, s := range w.stages {
		if s == "full" {
			fulls++
		}
	}
	if fulls < 3 {
		t.Fatalf("stages = %v: only fulls see the ports, the case needs three", w.stages)
	}
}

func TestNxdomainKillsOnResolve(t *testing.T) {
	w := &world{host: func(string) ingest.Host { return live() }}
	f, c := verifyFixture(t, w)
	serviceUp(t, f, c)
	w.answerWith(nxdomainHost)
	var last, svc string
	var states []string
	for range 12 {
		last, svc, _ = pass(t, f, c)
		states = append(states, last)
		if last == "inactive" {
			break
		}
	}
	if last != "inactive" {
		t.Fatalf("an nxdomain confirmed over 24 h must kill, got %v (stages %v)", states, w.stages)
	}
	if svc != "inactive" {
		t.Errorf("the services of a name that is gone must die with it, 8080 is %s", svc)
	}
	// The dns layer failing is re-measured on resolve, the cheap rung.
	resolves := 0
	for _, s := range w.stages {
		if s == "resolve" {
			resolves++
		}
	}
	if resolves < 3 {
		t.Errorf("stages = %v", w.stages)
	}
}

func TestResolverErrorsMakeUnobservable(t *testing.T) {
	w := &world{host: func(string) ingest.Host { return live() }}
	f, c := verifyFixture(t, w)
	pass(t, f, c)
	w.answerWith(func(n string) ingest.Host {
		return ingest.Host{Host: n, Status: "discovered", Reason: "resolver_error"}
	})
	var last string
	for range 6 {
		if last, _, _ = pass(t, f, c); last == "unobservable" {
			break
		}
	}
	if last != "unobservable" {
		t.Errorf("SERVFAIL three times is unobservable, got %s", last)
	}
}

func TestWildcardAnswersDoNotPromote(t *testing.T) {
	w := &world{host: func(n string) ingest.Host {
		return ingest.Host{Host: n, Status: "wildcard", Addresses: []string{"10.9.9.9"}}
	}}
	f, c := verifyFixture(t, w)
	ctx := context.Background()
	// slow.example.com is a candidate from the recon; follow it instead.
	if _, err := f.st.Pool.Exec(ctx, `UPDATE asset_current SET next_resolve_at = NULL, next_full_at = NULL;
		UPDATE asset_current SET next_resolve_at = '2026-10-02T00:00:00Z' WHERE key = 'slow.example.com'`); err != nil {
		t.Fatal(err)
	}
	c.set(time.Date(2026, 10, 2, 0, 1, 0, 0, time.UTC))
	if err := f.sched.Pass(ctx); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, f)
	if got := current(t, f.st, f.program.ID, "fqdn", "slow.example.com"); got.Lifecycle != "candidate" || *got.DnsState != "wildcard" {
		t.Errorf("a wildcard answer promoted the candidate: %s / %v", got.Lifecycle, *got.DnsState)
	}
}

// The origin behind a CDN is gone, and its host answers: the host's full comes
// back sooner until the death is confirmed, a day later rather than a week.
func TestADeadOriginIsConfirmedInADay(t *testing.T) {
	w := &world{host: func(string) ingest.Host { return live() }}
	f, c := verifyFixture(t, w)
	f.sched.Signatures = []ingest.Signature{{Name: "gone", Statuses: []int{521}}}
	serviceUp(t, f, c)
	w.answerWith(func(string) ingest.Host {
		h := live()
		h.Ports[1].HTTP = &ingest.HTTP{Scheme: "http", StatusCode: 521}
		return h
	})
	var first, dead time.Time
	for range 20 {
		host, svc, at := pass(t, f, c)
		if host != "active" {
			t.Fatalf("the host answers and went %s", host)
		}
		if svc == "flapping" && first.IsZero() {
			first = at
		}
		if svc == "inactive" {
			dead = at
			break
		}
	}
	if took := dead.Sub(first); dead.IsZero() || took < 24*time.Hour || took > 40*time.Hour {
		t.Errorf("confirmed dead after %s, want a little over a day", took)
	}
	// Confirmed, its host is back on the nominal cadence.
	if cur := current(t, f.st, f.program.ID, "fqdn", "db.example.com"); cur.NextFullAt.Sub(dead) < 48*time.Hour {
		t.Errorf("next full %s after the death", cur.NextFullAt.Sub(dead))
	}
}

// Services die with their host. When it comes back, the one on a port without
// HTTP is a candidate again, neither active nor dead.
func TestAServiceWithoutHTTPComesBackAsACandidate(t *testing.T) {
	w := &world{host: func(string) ingest.Host { return live() }}
	f, c := verifyFixture(t, w)
	serviceUp(t, f, c)
	up := w.host
	w.answerWith(nxdomainHost)
	for range 12 {
		if host, _, _ := pass(t, f, c); host == "inactive" {
			break
		}
	}
	db := func() string {
		return current(t, f.st, f.program.ID, "service", "db.example.com:5432/tcp").Lifecycle
	}
	if s := db(); s != "inactive" {
		t.Fatalf("5432 = %s on a dead host", s)
	}
	w.answerWith(up)
	if host, svc, _ := pass(t, f, c); host != "active" || svc != "active" || db() != "candidate" {
		t.Errorf("back up: host %s, 8080 %s, 5432 %s; want active, active, candidate", host, svc, db())
	}
}

// Archiving is announced with the move, or neither happens.
func TestStaleAssetsAreArchivedWithTheirChange(t *testing.T) {
	ctx := context.Background()
	w := &world{host: func(string) ingest.Host { return live() }}
	f, c := verifyFixture(t, w)
	state := func(since time.Time) {
		t.Helper()
		if _, err := f.st.Pool.Exec(ctx, `UPDATE asset_current SET lifecycle = 'inactive', lifecycle_since = $1 WHERE key = 'db.example.com'`, since); err != nil {
			t.Fatal(err)
		}
	}
	// No partition for this month: the change cannot be written.
	late := time.Date(2031, 1, 15, 0, 0, 0, 0, time.UTC)
	state(c.now())
	c.set(late)
	if err := f.sched.Pass(ctx); err == nil {
		t.Fatal("the change had no partition, the pass must fail")
	}
	if got := current(t, f.st, f.program.ID, "fqdn", "db.example.com"); got.Lifecycle != "inactive" {
		t.Fatalf("archived without its change: %s", got.Lifecycle)
	}
	if err := f.st.EnsurePartitions(ctx, late); err != nil {
		t.Fatal(err)
	}
	if err := f.sched.Pass(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = f.st.Pool.QueryRow(ctx, `SELECT count(*) FROM change c JOIN asset a ON a.id = c.asset_id
		WHERE a.key = 'db.example.com' AND c.kind = 'lifecycle_changed' AND c.after->>'lifecycle' = 'archived'`).Scan(&n)
	if got := current(t, f.st, f.program.ID, "fqdn", "db.example.com"); got.Lifecycle != "archived" || n != 1 {
		t.Errorf("%s with %d changes, want archived with one", got.Lifecycle, n)
	}
}

// Archived is a decision of its own: a host's death does not undo it, and the
// port seen open again does.
func TestAnArchivedServiceComesBackWithItsPortOnly(t *testing.T) {
	ctx := context.Background()
	w := &world{host: func(string) ingest.Host { return live() }}
	f, c := verifyFixture(t, w)
	serviceUp(t, f, c)
	if _, err := f.st.Pool.Exec(ctx, `UPDATE asset_current SET lifecycle = 'archived' WHERE key = 'db.example.com:5432/tcp'`); err != nil {
		t.Fatal(err)
	}
	db := func() string {
		return current(t, f.st, f.program.ID, "service", "db.example.com:5432/tcp").Lifecycle
	}
	w.answerWith(nxdomainHost)
	host := ""
	for range 12 {
		if host, _, _ = pass(t, f, c); host == "inactive" {
			break
		}
	}
	if host != "inactive" || db() != "archived" {
		t.Fatalf("host %s, 5432 %s; want inactive, archived", host, db())
	}
	w.answerWith(func(string) ingest.Host { return live() })
	pass(t, f, c)
	if db() != "candidate" {
		t.Errorf("its port is open again: 5432 = %s, want candidate", db())
	}
}
