//go:build integration

package inventory_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/JoshuaMart/recon/internal/inventory"
	"github.com/JoshuaMart/recon/internal/scope"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// What an include names exists for the program, before any scan. An apex or a
// network names no host, and an exclusion must not create what it excludes.
func TestRefreshDeclaresWhatIncludesName(t *testing.T) {
	f := setup(t)
	for _, r := range []scope.Rule{
		apex, excluded,
		{Kind: scope.Include, Matcher: scope.CIDR, Pattern: "10.0.0.0/24"},
		{Kind: scope.Include, Matcher: scope.FQDN, Pattern: "www.other.org"},
		{Kind: scope.Include, Matcher: scope.URLPrefix, Pattern: "https://shop.other.org/app"},
		{Kind: scope.Exclude, Matcher: scope.URLPrefix, Pattern: "https://www.example.com/private"},
	} {
		f.open(t, r)
	}
	if r := f.refresh(t, "off"); r.Declared != 2 {
		t.Errorf("refresh = %+v, want 2 declared", r)
	}
	assets, err := f.st.Q.ListProgramAssets(context.Background(), f.program.ID)
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, a := range assets {
		keys = append(keys, a.Key+" "+a.ScopeStatus)
	}
	slices.Sort(keys)
	want := []string{
		"https://shop.other.org/app in_scope", "shop.other.org in_scope", "shop.other.org:443/tcp in_scope", "www.other.org in_scope",
	}
	if !slices.Equal(keys, want) {
		t.Errorf("assets = %q, want %q", keys, want)
	}
	if r := f.refresh(t, "off"); r.Declared != 0 || r.Reclassified != 0 {
		t.Errorf("a second refresh = %+v, want nothing", r)
	}
}

// A port decides for a url_prefix include: the service on another one is not
// what the program put in scope.
func TestRefreshReadsThePortOfAService(t *testing.T) {
	f := setup(t)
	f.declare(t, f.writer(), "https://shop.other.org/app")
	f.declare(t, f.writer(), "https://shop.other.org:8443/")
	f.open(t, scope.Rule{Kind: scope.Include, Matcher: scope.URLPrefix, Pattern: "https://shop.other.org/app"})
	f.refresh(t, "off")
	for key, want := range map[string]string{"shop.other.org:443/tcp": scope.InScope, "shop.other.org:8443/tcp": scope.Unknown} {
		if got := f.current(t, key).ScopeStatus; got != want {
			t.Errorf("%s = %s, want %s", key, got, want)
		}
	}
}

// The due dates are the queue: a host out of the perimeter with a date left is
// probed, against the rule that was just written.
func TestRefreshMovesTheDatesWithTheRules(t *testing.T) {
	f := setup(t)
	f.open(t, apex)
	f.declare(t, f.writer(apex), "api.example.com")
	f.declare(t, f.writer(apex), "www.example.com")
	f.refresh(t, "off")
	www := f.current(t, "www.example.com").NextResolveAt
	if www == nil || f.current(t, "api.example.com").NextResolveAt == nil {
		t.Fatal("hosts in scope got no date")
	}

	rule := f.open(t, excluded)
	if r := f.refresh(t, "off"); r.Reclassified != 1 {
		t.Errorf("refresh = %+v, want api moved", r)
	}
	if got := f.current(t, "api.example.com"); got.ScopeStatus != scope.OutOfScope || got.NextResolveAt != nil || got.NextFullAt != nil {
		t.Errorf("excluded: %s, due %v %v", got.ScopeStatus, got.NextResolveAt, got.NextFullAt)
	}
	if got := f.current(t, "www.example.com").NextResolveAt; got == nil || !got.Equal(*www) {
		t.Errorf("another host's date moved from %v to %v", www, got)
	}

	if _, err := f.st.Q.CloseRule(context.Background(), sqlcgen.CloseRuleParams{ID: rule.ID, Now: f.now}); err != nil {
		t.Fatal(err)
	}
	f.refresh(t, "off")
	if got := f.current(t, "api.example.com"); got.ScopeStatus != scope.InScope || got.NextResolveAt == nil {
		t.Errorf("back in: %s, due %v", got.ScopeStatus, got.NextResolveAt)
	}
	if n := f.count(t, `SELECT count(*) FROM change WHERE kind = 'scope_changed'`); n != 2 {
		t.Errorf("%d scope changes, want out and back", n)
	}
}

// A recon queued by a rule sends traffic to a target nobody pressed a button
// for: the program's own setting wins over the default, and its state over both.
func TestAutoScanFollowsTheProgram(t *testing.T) {
	for _, tc := range []struct {
		name, defaults, own, state string
		want                       int
	}{
		{"the default says yes", "on_new", "", "active", 1},
		{"the program says no", "on_new", "off", "active", 0},
		{"the program says yes", "off", "on_new", "active", 1},
		{"the program is paused", "on_new", "on_new", "paused", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := setup(t)
			f.setState(t, tc.state)
			if tc.own != "" {
				f.program.AutoScan = &tc.own
			}
			f.open(t, apex)
			if r := f.refresh(t, tc.defaults); r.AutoScans != tc.want {
				t.Errorf("%d recons queued, want %d", r.AutoScans, tc.want)
			}
			if n := f.count(t, `SELECT count(*) FROM run r JOIN wildcard w ON w.id = r.wildcard_id
				WHERE r.kind = 'recon' AND r.trigger = 'auto_scan' AND r.state = 'queued'`); n != tc.want {
				t.Errorf("%d recons of the wildcard queued by auto-scan, want %d", n, tc.want)
			}
		})
	}
}

// At startup every program catches up with rules the inventory did not follow,
// and a wildcard that was there before queues no recon: a restart would scan
// everything.
func TestRefreshAllCatchesUpWithoutScanning(t *testing.T) {
	ctx := context.Background()
	f := setup(t)
	other := f.newProgram(t, "Other")
	for _, p := range []sqlcgen.Program{f.program, other} {
		onNew := "on_new"
		if _, err := f.st.Q.UpdateProgram(ctx, sqlcgen.UpdateProgramParams{ID: p.ID, Name: p.Name, State: "active", AutoScan: &onNew, Now: f.now}); err != nil {
			t.Fatal(err)
		}
		f.program = p
		f.declare(t, f.writer(), "api.example.com") // as yet under no rule
		f.open(t, apex)
	}
	r, err := inventory.RefreshAll(ctx, f.st.Pool, f.st.Q, f.now.Add(time.Hour))
	if err != nil || r.Reclassified != 2 {
		t.Fatalf("refresh = %+v, %v; want one host of each program", r, err)
	}
	if n := f.count(t, `SELECT count(*) FROM asset_current WHERE scope_status = 'in_scope' AND next_resolve_at IS NOT NULL`); n != 2 {
		t.Errorf("%d hosts in scope with a date, want 2", n)
	}
	if n := f.count(t, `SELECT count(*) FROM run`); n != 0 {
		t.Errorf("a restart queued %d recons", n)
	}
}

// SyncSchedule is what a pause, an archive and a return go through.
func TestDatesFollowTheProgramsState(t *testing.T) {
	ctx := context.Background()
	f := setup(t)
	f.open(t, apex)
	for _, h := range []string{"api.example.com", "www.example.com", "gone.example.com", "www.other.org"} {
		f.declare(t, f.writer(apex), h)
	}
	if _, err := f.st.Pool.Exec(ctx, `UPDATE asset_current SET lifecycle = 'archived', next_resolve_at = $1 WHERE key = 'gone.example.com'`, f.now); err != nil {
		t.Fatal(err)
	}
	sync := func() {
		t.Helper()
		if err := inventory.SyncSchedule(ctx, f.st.Q, f.program.ID, f.now); err != nil {
			t.Fatal(err)
		}
	}
	due := func() (keys []string) {
		t.Helper()
		for _, k := range []string{"api.example.com", "gone.example.com", "www.example.com", "www.other.org"} {
			if c := f.current(t, k); c.NextResolveAt != nil || c.NextFullAt != nil {
				keys = append(keys, k)
			}
		}
		return keys
	}
	inScope := []string{"api.example.com", "www.example.com"}
	for _, state := range []string{"paused", "archived"} {
		f.setState(t, "active")
		sync()
		if got := due(); !slices.Equal(got, inScope) {
			t.Fatalf("active: due %v, want %v: neither the archived host nor the one out of scope", got, inScope)
		}
		// A full date alone counts as one: it must go too.
		if _, err := f.st.Pool.Exec(ctx, `UPDATE asset_current SET next_resolve_at = NULL, next_full_at = $1 WHERE key = 'www.example.com'`, f.now); err != nil {
			t.Fatal(err)
		}
		f.setState(t, state)
		sync()
		if got := due(); len(got) != 0 {
			t.Errorf("%s: still due %v", state, got)
		}
	}
}
