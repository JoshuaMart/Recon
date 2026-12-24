//go:build integration

package ct

import (
	"context"
	"io"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JoshuaMart/recon/internal/scope"
	"github.com/JoshuaMart/recon/internal/store"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
	"github.com/JoshuaMart/recon/internal/store/storetest"
)

// feed is a program on example.com, without admin.example.com, and a stream
// that watches it.
type feed struct {
	*Stream
	st       *store.Store
	clock    *fakeClock
	program  uuid.UUID
	wildcard uuid.UUID
}

func newFeed(t *testing.T, perHour int) *feed {
	t.Helper()
	ctx := t.Context()
	st := storetest.New(t)
	c := &fakeClock{time.Date(2026, 10, 2, 12, 0, 0, 0, time.UTC)}
	// The migration creates the partitions of the real month, not of this one.
	if err := st.EnsurePartitions(ctx, c.now()); err != nil {
		t.Fatal(err)
	}
	p, err := st.Q.CreateManualProgram(ctx, sqlcgen.CreateManualProgramParams{Name: "Example", Now: c.now()})
	if err != nil {
		t.Fatal(err)
	}
	f := &feed{st: st, clock: c, program: p.ID, Stream: &Stream{
		Store: st, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Now: c.now, MaxPerHour: perHour, Reload: time.Hour,
	}}
	f.rule(t, scope.Include, scope.Apex, "example.com")
	f.rule(t, scope.Exclude, scope.FQDN, "admin.example.com")
	if err := st.Pool.QueryRow(ctx, `SELECT id FROM wildcard`).Scan(&f.wildcard); err != nil {
		t.Fatal(err)
	}
	if err := f.LoadApexes(ctx); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *feed) rule(t *testing.T, kind, matcher, pattern string) {
	t.Helper()
	r := scope.Rule{Kind: kind, Matcher: matcher, Pattern: pattern}
	if _, err := scope.OpenRule(t.Context(), f.st.Q, f.program, r, "local", nil, f.clock.now()); err != nil {
		t.Fatal(err)
	}
}

func (f *feed) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	tag, err := f.st.Pool.Exec(t.Context(), sql, args...)
	if err != nil || tag.RowsAffected() == 0 {
		t.Fatalf("%s: %d rows, %v", sql, tag.RowsAffected(), err)
	}
}

// sees handles one certificate with these names.
func (f *feed) sees(t *testing.T, names ...string) {
	t.Helper()
	if err := f.Handle(t.Context(), Certificate{Names: names, Issuer: "Let's Encrypt YE2", Log: "Google Argon2027h1", Seen: f.clock.now()}); err != nil {
		t.Fatal(err)
	}
}

func (f *feed) hosts(t *testing.T) []string {
	t.Helper()
	assets, err := f.st.Q.ListProgramAssets(t.Context(), f.program)
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, a := range assets {
		keys = append(keys, a.Key)
	}
	slices.Sort(keys)
	return keys
}

type host struct {
	scope, lifecycle string
	lane             bool
	resolve          *time.Time
	backoff          int
}

// host reads a name's state, and fails when it was never stored: out of the
// lane is not the same as unknown.
func (f *feed) host(t *testing.T, key string) host {
	t.Helper()
	var h host
	err := f.st.Pool.QueryRow(t.Context(), `SELECT scope_status, lifecycle, ct_lane, next_resolve_at, backoff_tier
		FROM asset_current WHERE key = $1`, key).Scan(&h.scope, &h.lifecycle, &h.lane, &h.resolve, &h.backoff)
	if err != nil {
		t.Fatalf("%s: %v", key, err)
	}
	return h
}

func TestACertificateNameEntersTheLane(t *testing.T) {
	f := newFeed(t, 10)
	f.sees(t, "staging.example.com")
	h := f.host(t, "staging.example.com")
	if h.lifecycle != "candidate" || !h.lane || h.resolve == nil || !h.resolve.Equal(f.clock.now()) {
		t.Errorf("staging = %+v, want a candidate in the lane, resolve due now", h)
	}
	var source, step string
	if err := f.st.Pool.QueryRow(t.Context(), `SELECT discovery_source, discovery_path->0->>'step' FROM asset`).Scan(&source, &step); err != nil {
		t.Fatal(err)
	}
	if source != "certstream" || step != "certificate" {
		t.Errorf("lineage = %s %s", source, step)
	}
}

func TestACertificateCreatesOnlyNamesUnderAWildcard(t *testing.T) {
	f := newFeed(t, 10)
	f.sees(t, "staging.example.com", "*.example.com", "*.api.example.com", "example.com.evil.net", "other.org")
	if got := f.hosts(t); !slices.Equal(got, []string{"staging.example.com"}) {
		t.Errorf("created %v, want staging.example.com alone", got)
	}
}

// Kept, so that it is known, and never probed.
func TestAnExcludedNameStaysOutOfTheLane(t *testing.T) {
	f := newFeed(t, 1)
	f.sees(t, "admin.example.com")
	if h := f.host(t, "admin.example.com"); h.scope != "out_of_scope" || h.lane || h.resolve != nil {
		t.Errorf("admin = %+v, want out of scope, out of the lane, never due", h)
	}
	if n := f.created(); n != 0 {
		t.Errorf("%d candidates counted, want none", n)
	}
	// It was stored, so it counts under the ceiling.
	f.sees(t, "staging.example.com")
	if got := f.hosts(t); !slices.Equal(got, []string{"admin.example.com"}) {
		t.Errorf("stored %v past a ceiling of 1", got)
	}
}

func TestTheCeilingHoldsForTheHour(t *testing.T) {
	f := newFeed(t, 2)
	f.sees(t, "a.example.com", "b.example.com", "c.example.com")
	if got := f.hosts(t); !slices.Equal(got, []string{"a.example.com", "b.example.com"}) {
		t.Fatalf("stored %v, want the first two", got)
	}
	// c was refused, not remembered: its next sighting brings it.
	f.clock.t = f.clock.t.Add(time.Hour)
	f.sees(t, "c.example.com")
	if !f.host(t, "c.example.com").lane {
		t.Error("the next hour refused a name")
	}
}

// The renewals of a known perimeter do not use up the hour of a new name.
func TestAKnownNameTakesNoPlaceUnderTheCeiling(t *testing.T) {
	f := newFeed(t, 1)
	f.sees(t, "a.example.com")
	f.clock.t = f.clock.t.Add(3 * cacheTTL)
	f.sees(t, "a.example.com", "new.example.com")
	if got := f.hosts(t); !slices.Contains(got, "new.example.com") {
		t.Errorf("stored %v: a renewal took the place of a new name", got)
	}
}

func TestANewCertificateRevivesAnArchivedName(t *testing.T) {
	f := newFeed(t, 10)
	f.sees(t, "a.example.com")
	f.exec(t, `UPDATE asset_current SET lifecycle = 'archived', ct_lane = false, next_resolve_at = NULL, backoff_tier = 4`)
	f.clock.t = f.clock.t.Add(3 * cacheTTL)
	f.sees(t, "a.example.com")
	h := f.host(t, "a.example.com")
	if h.lifecycle != "candidate" || !h.lane || h.resolve == nil || !h.resolve.Equal(f.clock.now()) || h.backoff != 0 {
		t.Errorf("a = %+v, want a candidate in the lane, due now, at the start of its curve", h)
	}
}

func TestACertificateLeavesALivingNameAlone(t *testing.T) {
	for _, state := range []string{"active", "inactive", "candidate"} {
		t.Run(state, func(t *testing.T) {
			f := newFeed(t, 10)
			f.sees(t, "a.example.com")
			f.exec(t, `UPDATE asset_current SET lifecycle = $1, ct_lane = false, next_resolve_at = NULL`, state)
			f.clock.t = f.clock.t.Add(3 * cacheTTL)
			f.sees(t, "a.example.com")
			if h := f.host(t, "a.example.com"); h.lifecycle != state || h.lane || h.resolve != nil {
				t.Errorf("a = %+v, want it left %s, out of the lane", h, state)
			}
		})
	}
}

// Rules and state are read with the name, not with the apexes.
func TestAnExclusionHoldsBeforeTheNextReload(t *testing.T) {
	f := newFeed(t, 10)
	f.rule(t, scope.Exclude, scope.FQDN, "late.example.com")
	f.sees(t, "late.example.com")
	if h := f.host(t, "late.example.com"); h.scope != "out_of_scope" || h.lane {
		t.Errorf("a name excluded since the last load = %+v", h)
	}
}

func TestAPauseHoldsBeforeTheNextReload(t *testing.T) {
	f := newFeed(t, 10)
	f.exec(t, `UPDATE program SET state = 'paused'`)
	f.sees(t, "staging.example.com")
	if got := f.hosts(t); len(got) != 0 {
		t.Errorf("a paused program gained %v", got)
	}
}

// A name under two wildcards is written for each, whatever becomes of the
// other.
func TestAFailedWriteDoesNotKeepTheOthersOut(t *testing.T) {
	f := newFeed(t, 10)
	gone := Target{ProgramID: uuid.New(), WildcardID: uuid.New(), Apex: "staging.example.com"}
	f.index.Add(gone) // walked first
	cert := Certificate{Names: []string{"staging.example.com"}}
	if err := f.Handle(t.Context(), cert); err == nil {
		t.Fatal("a program that does not exist was written to")
	}
	if !f.host(t, "staging.example.com").lane {
		t.Error("a write that failed kept the other wildcard's out")
	}
}

func TestAnApexCountsWhatItsCertificatesBring(t *testing.T) {
	f := newFeed(t, 2)
	read := func() (names, wildcards, dropped int64, last *time.Time) {
		t.Helper()
		if err := f.st.Pool.QueryRow(t.Context(), `SELECT names, wildcards, dropped, last_name_at FROM ct_apex WHERE wildcard_id = $1`,
			f.wildcard).Scan(&names, &wildcards, &dropped, &last); err != nil {
			t.Fatal(err)
		}
		return names, wildcards, dropped, last
	}
	first := f.clock.now()
	// An excluded name is one the feed brought; the third is past the ceiling.
	f.sees(t, "staging.example.com", "admin.example.com", "over.example.com", "*.example.com")
	f.Flush(t.Context())
	if n, w, d, last := read(); n != 3 || w != 1 || d != 1 || last == nil || !last.Equal(first) {
		t.Errorf("coverage = %d names, %d wildcards, %d dropped, last %v; want 3, 1, 1, %s", n, w, d, last, first)
	}
	// Written once, and added to what was there.
	f.Flush(t.Context())
	f.clock.t = f.clock.t.Add(time.Minute)
	f.sees(t, "*.api.example.com")
	f.Flush(t.Context())
	if n, w, d, last := read(); n != 3 || w != 2 || d != 1 || last == nil || !last.Equal(first) {
		t.Errorf("after two more flushes = %d, %d, %d, last %v; want 3, 2, 1, %s", n, w, d, last, first)
	}
}

func TestAWildcardOffTheFeedIsNotWatched(t *testing.T) {
	f := newFeed(t, 10)
	watched := func() (n int) {
		t.Helper()
		if err := f.st.Pool.QueryRow(t.Context(), `SELECT count(*) FROM ct_apex`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	reload := func() {
		t.Helper()
		if err := f.LoadApexes(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if watched() != 1 {
		t.Fatal("the wildcard is not watched to begin with")
	}
	f.exec(t, `UPDATE wildcard SET ct_watch = false`)
	reload()
	f.sees(t, "staging.example.com")
	if got := f.hosts(t); len(got) != 0 || watched() != 0 {
		t.Errorf("off the feed: stored %v, %d apexes counted as watched", got, watched())
	}
	f.exec(t, `UPDATE wildcard SET ct_watch = true`)
	reload()
	f.sees(t, "staging.example.com")
	if got := f.hosts(t); len(got) != 1 || watched() != 1 {
		t.Errorf("back on the feed: stored %v, %d apexes watched", got, watched())
	}
}

// A wildcard added is followed within Reload, and the database is not read
// before that.
func TestTheApexesAreReloadedWhenDue(t *testing.T) {
	f := newFeed(t, 10)
	f.rule(t, scope.Include, scope.Apex, "new.io")
	f.clock.t = f.clock.t.Add(f.Reload - time.Second)
	f.reloadIfDue(context.Background())
	if _, targets, _ := f.index.Match("www.new.io"); len(targets) != 0 {
		t.Error("reloaded before it was due")
	}
	f.clock.t = f.clock.t.Add(time.Second)
	f.reloadIfDue(context.Background())
	if _, targets, _ := f.index.Match("www.new.io"); len(targets) != 1 {
		t.Error("a new wildcard is not followed once the reload is due")
	}
}
