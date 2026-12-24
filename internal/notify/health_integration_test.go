//go:build integration

package notify

import (
	"context"
	"testing"
	"time"

	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
	"github.com/JoshuaMart/recon/internal/store/storetest"
)

func TestWatcherAnnouncesABreakOnceThenTheRecovery(t *testing.T) {
	st := storetest.New(t)
	c := newClock()
	ok := false
	// A watcher of its own for each pass: a restart neither repeats an
	// announcement nor forgets a failure.
	check := func() {
		t.Helper()
		pass(t, &Watcher{
			Pool: st.Pool, Q: st.Q, Log: quiet, Now: c.now, BrokenAfter: 5 * time.Minute,
			Checks: []Check{{Component: "FastRecon", Probe: func(context.Context) (bool, string) { return ok, "unreachable" }}},
		})
	}
	kinds := func() []string {
		var out []string
		for _, n := range notifications(t, st) {
			out = append(out, n.Kind)
		}
		return out
	}

	check()
	c.add(4 * time.Minute)
	check()
	if got := kinds(); len(got) != 0 {
		t.Fatalf("announced before broken_after: %v", got)
	}
	c.add(2 * time.Minute)
	check()
	c.add(time.Minute)
	check()
	if got := kinds(); len(got) != 1 || got[0] != KindBroken {
		t.Fatalf("want one broken, got %v", got)
	}
	if title := notifications(t, st)[0].Title; title != "FastRecon is failing: unreachable" {
		t.Fatalf("title = %q", title)
	}
	ok = true
	check()
	check()
	if got := kinds(); len(got) != 2 || got[0] != KindRecovered {
		t.Fatalf("want one recovered after it, got %v", got)
	}

	// A blip shorter than broken_after says nothing.
	ok = false
	check()
	ok = true
	check()
	if got := kinds(); len(got) != 2 {
		t.Fatalf("a short blip notified: %v", got)
	}
}

// A component that left the configuration while failing is not checked any
// more: it must not stay a problem forever.
func TestWatcherForgetsWhatIsNoLongerChecked(t *testing.T) {
	st := storetest.New(t)
	c := newClock()
	down := func(context.Context) (bool, string) { return false, "unreachable" }
	w := &Watcher{Pool: st.Pool, Q: st.Q, Log: quiet, Now: c.now, BrokenAfter: 5 * time.Minute, Checks: []Check{
		{Component: "CT feed", Probe: down}, {Component: "FastRecon", Probe: down},
	}}
	for range 2 {
		pass(t, w)
		w.Checks = w.Checks[1:]
	}
	got, err := st.Q.FailingComponents(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Component != "FastRecon" {
		t.Fatalf("failing = %+v, want FastRecon only", got)
	}
}

// The sync fails when its last pass did, whatever it said before.
func TestSyncCheckReadsTheLastPass(t *testing.T) {
	st := storetest.New(t)
	ctx := context.Background()
	c := newClock()
	expect := func(when string, want bool, detail string) {
		t.Helper()
		if ok, got := SyncCheck(st.Q).Probe(ctx); ok != want || got != detail {
			t.Errorf("%s: %v %q, want %v %q", when, ok, got, want, detail)
		}
	}
	fail := func(msg string) {
		t.Helper()
		c.add(time.Hour)
		if err := st.Q.SyncFailed(ctx, sqlcgen.SyncFailedParams{Error: msg, Now: c.now()}); err != nil {
			t.Fatal(err)
		}
	}
	expect("before any pass", true, "")
	fail("401")
	expect("a first pass that failed", false, "401")
	c.add(time.Hour)
	if err := st.Q.SyncSucceeded(ctx, sqlcgen.SyncSucceededParams{Now: c.now(), Summary: []byte(`{}`)}); err != nil {
		t.Fatal(err)
	}
	expect("a success after it", true, "")
	fail("suspicious: 40 programs gone")
	expect("a failure after the success", false, "suspicious: 40 programs gone")
}

// A state that cannot be read says nothing of the sync, least of all that it
// is back.
func TestSyncCheckDoesNotReadAFaultAsHealth(t *testing.T) {
	st := storetest.New(t)
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	if ok, detail := SyncCheck(st.Q).Probe(gone); ok || detail != "its state cannot be read" {
		t.Errorf("an unreadable state reads as %v %q", ok, detail)
	}
}
