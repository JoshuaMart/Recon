//go:build integration

package notify

import (
	"context"
	"testing"
	"time"

	"github.com/JoshuaMart/recon/internal/search"
	"github.com/JoshuaMart/recon/internal/store"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
	"github.com/JoshuaMart/recon/internal/store/storetest"
)

// alert saves an alerting search, and evaluates it once.
func alert(t *testing.T, ev *Evaluator, name, query string) sqlcgen.SavedSearch {
	t.Helper()
	s, err := ev.Q.CreateSavedSearch(context.Background(), sqlcgen.CreateSavedSearchParams{Name: name, Query: query, View: "services", Alert: true, Now: ev.Now()})
	if err != nil {
		t.Fatal(err)
	}
	pass(t, ev)
	return s
}

// edit changes a saved search as the API does.
func edit(t *testing.T, ev *Evaluator, s sqlcgen.SavedSearch) {
	t.Helper()
	ctx := context.Background()
	if _, err := ev.Q.UpdateSavedSearch(ctx, sqlcgen.UpdateSavedSearchParams{
		ID: s.ID, Name: s.Name, Query: s.Query, View: s.View, Alert: s.Alert, Now: ev.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	if !s.Alert {
		if err := ev.Q.ClearMatches(ctx, s.ID); err != nil {
			t.Fatal(err)
		}
	}
}

// announced is how many assets the messages count, by their title.
func announced(t *testing.T, st *store.Store) map[string]int {
	t.Helper()
	out := map[string]int{}
	for _, n := range notifications(t, st) {
		out[n.Title] += int(n.Total)
	}
	return out
}

func TestAlertNotifiesOnlyWhatEnters(t *testing.T) {
	st := storetest.New(t)
	ctx := context.Background()
	pid := program(t, st)
	host(t, st, pid, "a.acme.com")
	ev := &Evaluator{Pool: st.Pool, Q: st.Q, Log: quiet, Now: newClock().now, PublicURL: "http://recon.test"}
	alert(t, ev, "Hosts", "kind:fqdn -triage:ignored")
	if got := notifications(t, st); len(got) != 0 {
		t.Fatalf("switching an alert on notified the inventory it already matches: %+v", got)
	}

	b := host(t, st, pid, "b.acme.com")
	pass(t, ev)
	got := notifications(t, st)
	if len(got) != 1 || got[0].Total != 1 || got[0].Items[0] != "b.acme.com" {
		t.Fatalf("b entered: got %+v", got)
	}
	pass(t, ev)
	if n := announced(t, st)["Hosts"]; n != 1 {
		t.Fatalf("a match that stays notified again: total %d", n)
	}

	// Leaving drops the match, so coming back notifies again.
	if _, err := st.Pool.Exec(ctx, `INSERT INTO triage (asset_id, state) VALUES ($1, 'ignored')`, b); err != nil {
		t.Fatal(err)
	}
	pass(t, ev)
	if _, err := st.Pool.Exec(ctx, `UPDATE triage SET state = 'seen' WHERE asset_id = $1`, b); err != nil {
		t.Fatal(err)
	}
	pass(t, ev)
	if n := announced(t, st)["Hosts"]; n != 2 {
		t.Fatalf("b left and came back: total %d, want 2", n)
	}
}

// What arrived while an alert was off is not news when it is back on. A new
// name changes nothing of what the search selects: it goes on.
func TestAnAlertTurnedOnAgainStartsOver(t *testing.T) {
	st := storetest.New(t)
	pid := program(t, st)
	ev := &Evaluator{Pool: st.Pool, Q: st.Q, Log: quiet, Now: newClock().now}
	s := alert(t, ev, "Hosts", "kind:fqdn")

	s.Alert = false
	edit(t, ev, s)
	host(t, st, pid, "a.acme.com")
	pass(t, ev)
	s.Alert = true
	edit(t, ev, s)
	pass(t, ev)
	if got := announced(t, st); len(got) != 0 {
		t.Fatalf("off then on, it announced %v", got)
	}

	s.Name = "Names"
	edit(t, ev, s)
	host(t, st, pid, "b.acme.com")
	pass(t, ev)
	if got := announced(t, st); len(got) != 1 || got["Names"] != 1 {
		t.Fatalf("renamed, it announced %v, want the new host", got)
	}
}

// An alert edited while a pass runs starts over: the pass must not mark the
// new query as evaluated, or its whole result would notify next.
func TestAnAlertEditedDuringAPassStartsOver(t *testing.T) {
	st := storetest.New(t)
	ctx := context.Background()
	host(t, st, program(t, st), "a.acme.com")
	ev := &Evaluator{Pool: st.Pool, Q: st.Q, Log: quiet, Now: newClock().now}
	s := alert(t, ev, "Hosts", "host:none.acme.com")
	read, err := st.Q.AlertingSearches(ctx)
	if err != nil {
		t.Fatal(err)
	}
	s.Query = "kind:fqdn"
	edit(t, ev, s)
	if err := ev.evaluate(ctx, read[0]); err != nil {
		t.Fatal(err)
	}
	pass(t, ev)
	if got := notifications(t, st); len(got) != 0 {
		t.Fatalf("the edited alert notified what it already matched: %+v", got)
	}
}

// A search the language no longer accepts must not silence the others.
func TestASearchThatFailsDoesNotStopTheOthers(t *testing.T) {
	st := storetest.New(t)
	pid := program(t, st)
	ev := &Evaluator{Pool: st.Pool, Q: st.Q, Log: quiet, Now: newClock().now}
	alert(t, ev, "Broken", "gone:x")
	alert(t, ev, "Hosts", "kind:fqdn")
	host(t, st, pid, "a.acme.com")
	pass(t, ev)
	if got := announced(t, st); len(got) != 1 || got["Hosts"] != 1 {
		t.Fatalf("announced %v, want what the search that works found", got)
	}
}

// Past the cap, a sample would differ from pass to pass and read as entries:
// the search is left as it was instead.
func TestSearchPastTheCapIsNotEvaluated(t *testing.T) {
	st := storetest.New(t)
	pid := program(t, st)
	host(t, st, pid, "a.acme.com")
	ev := &Evaluator{Pool: st.Pool, Q: st.Q, Log: quiet, Now: newClock().now}
	alert(t, ev, "All", "kind:fqdn")
	host(t, st, pid, "b.acme.com")
	limit := search.MaxMatches
	search.MaxMatches = 1
	t.Cleanup(func() { search.MaxMatches = limit })
	pass(t, ev)
	if got := announced(t, st); len(got) != 0 {
		t.Fatalf("a search past the cap notified: %v", got)
	}
	// The match recorded before the cap is still there, and b still to come.
	search.MaxMatches = limit
	pass(t, ev)
	if got := announced(t, st); got["All"] != 1 {
		t.Fatalf("back under the cap, it announced %v, want b only", got)
	}
}

// A kick waits for what comes with it: the renders an ingestion triggers, the
// commit of the edit that kicked. The kicks before are one evaluation.
func TestAKickSettlesBeforeItsPass(t *testing.T) {
	st := storetest.New(t)
	c := newClock()
	const settle = 100 * time.Millisecond
	ev := &Evaluator{Pool: st.Pool, Q: st.Q, Log: quiet, Now: c.now, Every: time.Hour, Settle: settle}
	alert(t, ev, "Hosts", "kind:fqdn")
	evaluated := make(chan time.Time, 10)
	ev.Now = func() time.Time { evaluated <- time.Now(); return c.now() }
	for range 3 {
		ev.Kick() // nothing reads them yet, and none blocks
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	ended := make(chan struct{})
	start := time.Now()
	go func() { defer close(ended); ev.Loop(ctx) }()
	select {
	case at := <-evaluated:
		if waited := at.Sub(start); waited < settle {
			t.Errorf("evaluated %s after the kick, want %s at least", waited, settle)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("a kick started no evaluation")
	}
	stop()
	<-ended
}
