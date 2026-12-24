//go:build integration

package scope_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/JoshuaMart/recon/internal/inventory"
	"github.com/JoshuaMart/recon/internal/scope"
	"github.com/JoshuaMart/recon/internal/store"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// wired is a syncer with the inventory behind it, as serve builds it, and
// auto-scan on.
func wired(t *testing.T, st *store.Store, src scope.Source) *scope.Syncer {
	t.Helper()
	s := newSyncer(st, src)
	// The changes are written in the month of its clock.
	if err := st.EnsurePartitions(context.Background(), s.Now()); err != nil {
		t.Fatal(err)
	}
	s.Refresh = func(ctx context.Context, q *sqlcgen.Queries, p sqlcgen.Program, now time.Time) error {
		_, err := inventory.Refresh(ctx, q, p, "on_new", now)
		return err
	}
	s.Reschedule = inventory.SyncSchedule
	return s
}

// hostState is a host's scope, and whether it is due for a probe.
func hostState(t *testing.T, st *store.Store, key string) (status string, due bool) {
	t.Helper()
	if err := st.Pool.QueryRow(context.Background(), `SELECT scope_status, next_resolve_at IS NOT NULL OR next_full_at IS NOT NULL
		FROM asset_current WHERE kind = 'fqdn' AND key = $1`, key).Scan(&status, &due); err != nil {
		t.Fatalf("%s: %v", key, err)
	}
	return status, due
}

func reconsOf(t *testing.T, st *store.Store) (n int) {
	t.Helper()
	if err := st.Pool.QueryRow(context.Background(), `SELECT count(*) FROM run WHERE kind = 'recon' AND trigger = 'auto_scan'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// The platform is what says which hosts may be probed: the inventory, the due
// dates and the automatic recons follow each pass.
func TestTheInventoryFollowsTheSync(t *testing.T) {
	apex, www := entry("hackerone", "acme", "*.acme.com", "web"), entry("hackerone", "acme", "www.other.org", "web")
	keep, keep2 := entry("hackerone", "b", "*.b.com", "web"), entry("hackerone", "c", "*.c.com", "web")
	st, src, _ := synced(t, keep, keep2)
	s := wired(t, st, src)
	check := func(step, status string, due bool, recons int) {
		t.Helper()
		if gotStatus, gotDue := hostState(t, st, "www.other.org"); gotStatus != status || gotDue != due {
			t.Errorf("%s: www.other.org %s, due %v; want %s, %v", step, gotStatus, gotDue, status, due)
		}
		if n := reconsOf(t, st); n != recons {
			t.Errorf("%s: %d automatic recons so far, want %d", step, n, recons)
		}
	}

	src.entries = []scope.Entry{keep, keep2, apex, www}
	if sum := pass(t, s); sum.Refreshed != 1 {
		t.Errorf("pass = %+v, want the one program whose rules moved refreshed", sum)
	}
	check("a new program", "in_scope", true, 1)
	// What the platform names is not what you typed in: search tells them apart.
	var source string
	if err := st.Pool.QueryRow(context.Background(), `SELECT discovery_source FROM asset WHERE key = 'www.other.org'`).Scan(&source); err != nil || source != "scopesextractor" {
		t.Errorf("source = %s, %v; want scopesextractor", source, err)
	}

	src.entries = []scope.Entry{keep, keep2, apex}
	pass(t, s)
	check("its host leaves the scope", "unknown", false, 1)

	src.entries = []scope.Entry{keep, keep2, apex, www}
	pass(t, s)
	check("its host is back", "in_scope", true, 1)

	src.entries = []scope.Entry{keep, keep2}
	if sum := pass(t, s); sum.Archived != 1 {
		t.Fatalf("pass = %+v", sum)
	}
	check("the program leaves the platform", "in_scope", false, 1)

	src.entries = []scope.Entry{keep, keep2, apex, www}
	pass(t, s)
	check("the program returns, its rules as they were", "in_scope", true, 1)

	// It leaves again, and returns with a wildcard more: active by then, so the
	// new one is scanned.
	src.entries = []scope.Entry{keep, keep2}
	pass(t, s)
	src.entries = []scope.Entry{keep, keep2, apex, www, entry("hackerone", "acme", "*.acme.io", "web")}
	pass(t, s)
	check("it returns with a new wildcard", "in_scope", true, 2)
}

// The answer is applied whole or not at all: a program left half done would keep
// assets under rules that moved.
func TestAPassThatFailsHalfwayChangesNothing(t *testing.T) {
	ctx := context.Background()
	a, b := entry("hackerone", "a", "*.a.com", "web"), entry("hackerone", "b", "*.b.com", "web")
	st, src, s := synced(t, a)
	boom := errors.New("boom")
	calls := 0
	s.Refresh = func(context.Context, *sqlcgen.Queries, sqlcgen.Program, time.Time) error {
		if calls++; calls == 2 {
			return boom
		}
		return nil
	}
	src.entries = []scope.Entry{a, entry("hackerone", "a", "new.a.com", "web"), b}
	if _, err := s.Run(ctx); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want the refresh's", err)
	}
	programs, err := st.Q.ListPrograms(ctx)
	if err != nil || len(programs) != 1 || programs[0].OpenRules != 1 {
		t.Errorf("after a failed pass: %+v, %v; want a alone with its rule", programs, err)
	}
	if state, err := st.Q.GetSyncState(ctx); err != nil || state.LastError == nil {
		t.Errorf("the failure is not recorded: %+v, %v", state, err)
	}
}

// The timer and the button at once: the second pass gives way, and that is not a
// failure the health check should report.
func TestTwoPassesAtOnce(t *testing.T) {
	ctx := context.Background()
	a := entry("hackerone", "a", "*.a.com", "web")
	st, src, slow := synced(t, a)
	src.entries = []scope.Entry{a, entry("hackerone", "b", "*.b.com", "web")}
	entered, leave := make(chan struct{}), make(chan struct{})
	slow.Refresh = func(context.Context, *sqlcgen.Queries, sqlcgen.Program, time.Time) error {
		close(entered)
		<-leave
		return nil
	}
	first := make(chan error, 1)
	go func() {
		_, err := slow.Run(ctx)
		first <- err
	}()
	select {
	case <-entered:
	case err := <-first:
		t.Fatalf("the first pass ended before its refresh: %v", err)
	}
	// Were it let in, it would wait for the first one's rows.
	short, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	_, err := newSyncer(st, src).Run(short)
	close(leave)
	if !errors.Is(err, scope.ErrRunning) {
		t.Errorf("the second pass: %v, want ErrRunning", err)
	}
	if err := <-first; err != nil {
		t.Errorf("the first pass: %v", err)
	}
	if state, err := st.Q.GetSyncState(ctx); err != nil || state.LastError != nil {
		t.Errorf("giving way was recorded as a failure: %+v, %v", state, err)
	}
	if programBySlug(t, st, "b").State != "active" {
		t.Error("the first pass did not finish")
	}
}
