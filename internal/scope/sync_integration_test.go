//go:build integration

package scope_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JoshuaMart/recon/internal/scope"
	"github.com/JoshuaMart/recon/internal/store"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
	"github.com/JoshuaMart/recon/internal/store/storetest"
)

type fakeSource struct{ entries []scope.Entry }

func (f *fakeSource) Scopes(context.Context) ([]scope.Entry, error) { return f.entries, nil }

type clock struct{ t time.Time }

func (c *clock) now() time.Time { c.t = c.t.Add(time.Minute); return c.t }

func entry(platform, slug, value, typ string) scope.Entry {
	return scope.Entry{Platform: platform, Slug: slug, ProgramName: slug + " program", Value: value, Type: typ, IsInScope: true, Bounty: true}
}

func newSyncer(st *store.Store, src scope.Source) *scope.Syncer {
	// Finer than what PostgreSQL keeps, as a real clock is: compared as it is with
	// a stored date, it would never be equal.
	c := &clock{t: time.Date(2026, 10, 1, 0, 0, 0, 123456789, time.UTC)}
	return &scope.Syncer{
		Store: st, Source: src, MaxRemovedRatio: 0.5, Now: c.now,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
}

func programBySlug(t *testing.T, st *store.Store, slug string) sqlcgen.Program {
	t.Helper()
	rows, err := st.Q.ListPrograms(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.Program.Slug != nil && *r.Program.Slug == slug {
			p, err := st.Q.GetProgram(context.Background(), r.Program.ID)
			if err != nil {
				t.Fatal(err)
			}
			return p
		}
	}
	t.Fatalf("no program %q", slug)
	return sqlcgen.Program{}
}

func openPatterns(t *testing.T, st *store.Store, id uuid.UUID) map[string]bool {
	t.Helper()
	rules, err := st.Q.ListRules(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, r := range rules {
		if r.ValidTo == nil {
			out[r.Origin+" "+r.Kind+" "+r.Matcher+" "+r.Pattern] = true
		}
	}
	return out
}

// synced returns a store after a first pass over entries, with what ran it.
func synced(t *testing.T, entries ...scope.Entry) (*store.Store, *fakeSource, *scope.Syncer) {
	t.Helper()
	st, src := storetest.New(t), &fakeSource{entries: entries}
	s := newSyncer(st, src)
	if sum := pass(t, s); sum.Created == 0 {
		t.Fatalf("first pass = %+v", sum)
	}
	return st, src, s
}

func pass(t *testing.T, s *scope.Syncer) scope.Summary {
	t.Helper()
	sum, err := s.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return sum
}

func threePrograms() []scope.Entry {
	return []scope.Entry{
		entry("hackerone", "a", "*.a.com", "web"),
		entry("hackerone", "b", "*.b.com", "web"),
		entry("hackerone", "c", "*.c.com", "web"),
	}
}

func TestSyncCreatesProgramsAndRules(t *testing.T) {
	st := storetest.New(t)
	s := newSyncer(st, &fakeSource{entries: []scope.Entry{
		entry("hackerone", "acme", "*.acme.com", "web"),
		entry("hackerone", "acme", "api.acme.com", "web"),
		entry("hackerone", "acme", "com.acme.app", "mobile"),
		entry("yeswehack", "foo", "*.foo.io", "web"),
		entry("intigriti", "bar", "https://bar.dev/app/", "web"),
	}})
	if sum := pass(t, s); sum.Created != 3 || sum.RulesOpened != 4 || sum.Untracked != 1 {
		t.Fatalf("first pass = %+v", sum)
	}
	acme := programBySlug(t, st, "acme")
	if got := openPatterns(t, st, acme.ID); !got["sync include apex acme.com"] || !got["sync include fqdn api.acme.com"] || len(got) != 2 {
		t.Fatalf("acme rules = %v", got)
	}
	// The same answer again changes nothing.
	sum := pass(t, s)
	if want := (scope.Summary{Programs: 3, Untracked: 1}); sum != want {
		t.Fatalf("the same answer = %+v, want %+v", sum, want)
	}
}

func TestSyncClosesWhatLeftAndKeepsLocalRules(t *testing.T) {
	ctx := context.Background()
	apex, api := entry("hackerone", "acme", "*.acme.com", "web"), entry("hackerone", "acme", "api.acme.com", "web")
	st, src, s := synced(t, apex, api)
	acme := programBySlug(t, st, "acme")
	if _, err := scope.OpenRule(ctx, st.Q, acme.ID, scope.Rule{Kind: scope.Exclude, Matcher: scope.FQDN, Pattern: "admin.acme.com"}, "local", nil, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	src.entries = []scope.Entry{apex}
	if sum := pass(t, s); sum.RulesClosed != 1 || sum.RulesOpened != 0 {
		t.Fatalf("pass after removal = %+v", sum)
	}
	got := openPatterns(t, st, acme.ID)
	if len(got) != 2 || !got["local exclude fqdn admin.acme.com"] || !got["sync include apex acme.com"] {
		t.Fatalf("rules after removal = %v", got)
	}
	rules, err := st.Q.ListRules(ctx, acme.ID)
	if err != nil || len(rules) != 3 {
		t.Fatalf("a closed rule must stay as history: %d rules, %v", len(rules), err)
	}
}

// What cannot become a rule is shown to be read by hand: it leaves the list with
// the platform's entry, and comes back with it.
func TestUntrackedValuesFollowTheAnswer(t *testing.T) {
	ctx := context.Background()
	apex, app := entry("hackerone", "acme", "*.acme.com", "web"), entry("hackerone", "acme", "com.acme.app", "mobile")
	st, src, s := synced(t, apex, app)
	id := programBySlug(t, st, "acme").ID
	for _, step := range []struct {
		name    string
		entries []scope.Entry
		want    int
	}{
		{"listed", []scope.Entry{apex, app}, 1},
		{"gone", []scope.Entry{apex}, 0},
		{"back", []scope.Entry{apex, app}, 1},
	} {
		src.entries = step.entries
		pass(t, s)
		if got, err := st.Q.ListUntracked(ctx, id); err != nil || len(got) != step.want {
			t.Fatalf("%s: untracked = %+v, %v; want %d", step.name, got, err, step.want)
		}
	}
}

func TestSyncArchivesAndReactivates(t *testing.T) {
	ctx := context.Background()
	all := threePrograms()
	st, src, s := synced(t, all...)

	// You archive b yourself.
	b := programBySlug(t, st, "b")
	user := "user"
	if err := st.Q.SetProgramState(ctx, sqlcgen.SetProgramStateParams{ID: b.ID, State: "archived", ArchivedBy: &user, Now: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}

	// c leaves the platform: one of two active programs, at the 50 % bound.
	src.entries = all[:2]
	if sum := pass(t, s); sum.Archived != 1 {
		t.Fatalf("pass = %+v", sum)
	}
	c := programBySlug(t, st, "c")
	if c.State != "archived" || *c.ArchivedBy != "sync" {
		t.Fatalf("c = %s by %v", c.State, c.ArchivedBy)
	}
	if got := openPatterns(t, st, c.ID); !got["sync include apex c.com"] {
		t.Fatalf("an archived program keeps its rules, got %v", got)
	}

	// Everything comes back: c is reactivated, b stays as you left it.
	src.entries = all
	if sum := pass(t, s); sum.Reactivated != 1 {
		t.Fatalf("pass = %+v", sum)
	}
	if c := programBySlug(t, st, "c"); c.State != "active" || c.ArchivedBy != nil {
		t.Fatalf("c = %s by %v", c.State, c.ArchivedBy)
	}
	if b := programBySlug(t, st, "b"); b.State != "archived" {
		t.Fatalf("b = %s, the sync must not undo your archive", b.State)
	}
}

// A short answer is more likely a fault of the platform's export than the end of
// half the programs, and archiving them stops everything that watches them.
func TestSyncRefusesASuspiciousAnswer(t *testing.T) {
	ctx := context.Background()
	all := threePrograms()
	st, src, s := synced(t, all...)
	for name, entries := range map[string][]scope.Entry{
		"empty answer":                         nil,
		"one of three programs, and a new one": {all[0], entry("hackerone", "a", "new.a.com", "web"), entry("hackerone", "d", "*.d.com", "web")},
	} {
		src.entries = entries
		if _, err := s.Run(ctx); !errors.Is(err, scope.ErrSuspicious) {
			t.Fatalf("%s: err = %v, want ErrSuspicious", name, err)
		}
		programs, err := st.Q.ListPrograms(ctx)
		if err != nil || len(programs) != 3 {
			t.Fatalf("%s: %d programs, %v; a refused pass must change nothing", name, len(programs), err)
		}
		for _, p := range programs {
			if p.Program.State != "active" || p.OpenRules != 1 {
				t.Errorf("%s: %s is %s with %d rules; a refused pass must change nothing", name, p.Program.Name, p.Program.State, p.OpenRules)
			}
		}
		state, err := st.Q.GetSyncState(ctx)
		if err != nil || state.LastError == nil || !state.LastErrorAt.After(*state.LastSuccessAt) {
			t.Errorf("%s: the refusal must be the last thing recorded, got %+v, %v", name, state, err)
		}
	}
}

// An empty answer is never the end of every program, whatever share you allow.
func TestAnEmptyAnswerIsRefusedAtAnyRatio(t *testing.T) {
	st, src, s := synced(t, threePrograms()...)
	s.MaxRemovedRatio = 1
	src.entries = nil
	if _, err := s.Run(context.Background()); !errors.Is(err, scope.ErrSuspicious) {
		t.Errorf("err = %v, want ErrSuspicious", err)
	}
	if a := programBySlug(t, st, "a"); a.State != "active" {
		t.Errorf("a = %s", a.State)
	}
}

// The share is of the active programs: one you paused is not missed by the
// watch, and does not make a mass departure look small either.
func TestTheGuardCountsActiveProgramsOnly(t *testing.T) {
	ctx := context.Background()
	all := threePrograms()
	st, src, s := synced(t, all...)
	if err := st.Q.SetProgramState(ctx, sqlcgen.SetProgramStateParams{ID: programBySlug(t, st, "a").ID, State: "paused", Now: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	// Only the paused one is left: two of two active programs would go.
	src.entries = all[:1]
	if _, err := s.Run(ctx); !errors.Is(err, scope.ErrSuspicious) {
		t.Fatalf("err = %v, want ErrSuspicious", err)
	}
	// It leaves alone: nothing active is missing, and it stays paused.
	src.entries = all[1:]
	if sum := pass(t, s); sum.Archived != 0 {
		t.Errorf("pass = %+v", sum)
	}
	if a := programBySlug(t, st, "a"); a.State != "paused" {
		t.Errorf("a = %s, want paused as you left it", a.State)
	}
}
