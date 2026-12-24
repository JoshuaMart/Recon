//go:build integration

package inventory_test

import (
	"context"
	"testing"
	"time"

	"github.com/JoshuaMart/recon/internal/inventory"
	"github.com/JoshuaMart/recon/internal/scope"
	"github.com/JoshuaMart/recon/internal/store"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
	"github.com/JoshuaMart/recon/internal/store/storetest"
)

type fixture struct {
	st      *store.Store
	program sqlcgen.Program
	now     time.Time
}

func setup(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{st: storetest.New(t), now: time.Now().UTC().Truncate(time.Microsecond)}
	f.program = f.newProgram(t, "Example")
	return f
}

func (f *fixture) newProgram(t *testing.T, name string) sqlcgen.Program {
	t.Helper()
	p, err := f.st.Q.CreateManualProgram(context.Background(), sqlcgen.CreateManualProgramParams{Name: name, Now: f.now})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// setState moves the program to state, and leaves its inventory as it was.
func (f *fixture) setState(t *testing.T, state string) {
	t.Helper()
	params := sqlcgen.SetProgramStateParams{ID: f.program.ID, State: state, Now: f.now}
	if state == "archived" {
		params.ArchivedBy = new("user")
	}
	if err := f.st.Q.SetProgramState(context.Background(), params); err != nil {
		t.Fatal(err)
	}
	f.program.State = state
}

// writer classifies with these rules, whatever the database holds.
func (f *fixture) writer(rules ...scope.Rule) *inventory.Writer {
	return &inventory.Writer{Q: f.st.Q, ProgramID: f.program.ID, Now: f.now, Classifier: scope.NewClassifier(rules)}
}

func (f *fixture) open(t *testing.T, r scope.Rule) sqlcgen.ScopeRule {
	t.Helper()
	row, err := scope.OpenRule(context.Background(), f.st.Q, f.program.ID, r, "local", nil, f.now)
	if err != nil {
		t.Fatal(err)
	}
	return row
}

func (f *fixture) declare(t *testing.T, w *inventory.Writer, entry string) inventory.Declared {
	t.Helper()
	d, err := w.Declare(context.Background(), entry, "manual")
	if err != nil {
		t.Fatal(err)
	}
	if d.Error != "" {
		t.Fatalf("declare %s: %s", entry, d.Error)
	}
	return d
}

func (f *fixture) refresh(t *testing.T, autoScan string) inventory.Refreshed {
	t.Helper()
	r, err := inventory.Refresh(context.Background(), f.st.Q, f.program, autoScan, f.now)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func (f *fixture) current(t *testing.T, key string) sqlcgen.AssetCurrent {
	t.Helper()
	assets, err := f.st.Q.ListProgramAssets(context.Background(), f.program.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range assets {
		if a.Key == key {
			c, err := f.st.Q.GetAssetCurrent(context.Background(), a.ID)
			if err != nil {
				t.Fatal(err)
			}
			return c
		}
	}
	t.Fatalf("no asset %q", key)
	return sqlcgen.AssetCurrent{}
}

func (f *fixture) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := f.st.Pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// agree checks that asset and asset_current say the same of every asset: the
// rules are applied on one, and search filters on the other.
func (f *fixture) agree(t *testing.T, after string) {
	t.Helper()
	if n := f.count(t, `SELECT count(*) FROM asset a LEFT JOIN asset_current c ON c.asset_id = a.id
		WHERE c.asset_id IS NULL OR c.scope_status <> a.scope_status OR c.last_seen <> a.last_seen
		   OR (c.kind, c.key, c.host, c.first_seen) IS DISTINCT FROM (a.kind, a.key, a.host, a.first_seen)`); n != 0 {
		t.Errorf("after %s, %d assets differ from their current state", after, n)
	}
}

var (
	apex     = scope.Rule{Kind: scope.Include, Matcher: scope.Apex, Pattern: "example.com"}
	excluded = scope.Rule{Kind: scope.Exclude, Matcher: scope.FQDN, Pattern: "api.example.com"}
)

// Every write that moves a scope or a sighting has to reach both tables.
func TestAssetsAndTheirCurrentStateAgree(t *testing.T) {
	ctx := context.Background()
	f := setup(t)
	f.open(t, apex)
	f.declare(t, f.writer(apex), "https://api.example.com/docs")
	f.agree(t, "a creation")

	later := f.writer(excluded)
	later.Now = f.now.Add(time.Hour)
	f.declare(t, later, "api.example.com")
	f.agree(t, "a scope move by an upsert")
	if got := f.current(t, "api.example.com"); got.ScopeStatus != scope.OutOfScope || !got.LastSeen.Equal(f.now) {
		t.Errorf("%s, last seen %s: want out_of_scope, and a declaration is not a sighting", got.ScopeStatus, got.LastSeen)
	}

	host := inventory.Asset{Kind: "fqdn", Key: "api.example.com", Host: "api.example.com", Source: "fastrecon", Lifecycle: "active", Sighting: true}
	if _, err := later.Upsert(ctx, host); err != nil {
		t.Fatal(err)
	}
	f.agree(t, "a sighting by an upsert")
	id := f.current(t, "api.example.com").AssetID
	if err := f.st.Q.SeeAsset(ctx, sqlcgen.SeeAssetParams{AssetID: id, Now: f.now.Add(2 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	f.agree(t, "a sighting by a verification")
	// A report ingested late does not take a sighting back.
	if _, err := f.writer(excluded).Upsert(ctx, host); err != nil {
		t.Fatal(err)
	}
	f.agree(t, "an older sighting")
	if got := f.current(t, "api.example.com").LastSeen; !got.Equal(f.now.Add(2 * time.Hour)) {
		t.Errorf("last seen %s went back in time", got)
	}

	// The rules in the database still include it.
	if n, err := inventory.Reclassify(ctx, f.st.Q, f.program.ID, f.now); err != nil || n != 1 {
		t.Fatalf("reclassified %d, %v; want the host alone", n, err)
	}
	f.agree(t, "a reclassification")
	if got := f.current(t, "api.example.com").ScopeStatus; got != scope.InScope {
		t.Errorf("scope = %s", got)
	}
	// Out, then back in: each move is told, once, whichever path wrote it.
	if n := f.count(t, `SELECT count(*) FROM change WHERE kind = 'scope_changed' AND asset_id = $1
		AND (before->>'scope', after->>'scope') IN (('in_scope', 'out_of_scope'), ('out_of_scope', 'in_scope'))`, id); n != 2 {
		t.Errorf("%d scope changes, want 2", n)
	}
}

// "Changed since" reads last_changed: the first look at a layer does not move it,
// nor the same answer again.
func TestOnlyADifferentObservationMarksAChange(t *testing.T) {
	ctx := context.Background()
	f := setup(t)
	w := f.writer(apex)
	f.declare(t, w, "api.example.com")
	id := f.current(t, "api.example.com").AssetID
	type page struct {
		Title string `json:"title"`
	}
	for i, tc := range []struct {
		title    string
		inserted bool
		changed  bool
	}{
		{"A", true, false}, // the first says how it is, not that it moved
		{"A", false, false},
		{"B", true, true},
	} {
		w.Now = f.now.Add(time.Duration(i) * time.Hour)
		res, err := w.Observe(ctx, id, "http", "ok", page{tc.title}, "1.0")
		if err != nil {
			t.Fatal(err)
		}
		cur := f.current(t, "api.example.com")
		if res.Inserted != tc.inserted || (cur.LastChanged != nil) != tc.changed {
			t.Errorf("observation %d: inserted %v, last changed %v", i, res.Inserted, cur.LastChanged)
		}
	}
	// The same page seen twice is one row, held until the second look.
	if n := f.count(t, `SELECT count(*) FROM observation WHERE asset_id = $1 AND data->>'title' = 'A'
		AND observed_at = $2 AND last_confirmed_at = $3`, id, f.now, f.now.Add(time.Hour)); n != 1 {
		t.Errorf("%d rows hold A from its first look to its second, want 1", n)
	}
}

// Two writers create the same asset at once: the second waits for the first,
// and must find it created rather than create it again.
func TestTwoWritersOfOneAssetCreateItOnce(t *testing.T) {
	ctx := context.Background()
	f := setup(t)
	write := func(q *sqlcgen.Queries, rules ...scope.Rule) (inventory.Written, error) {
		w := f.writer(rules...)
		w.Q = q
		return w.Upsert(ctx, inventory.Asset{Kind: "fqdn", Key: "twice.example.com", Host: "twice.example.com", Source: "manual", Lifecycle: "candidate"})
	}
	first, err := f.st.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = first.Rollback(ctx) }()
	if _, err := write(f.st.Q.WithTx(first)); err != nil {
		t.Fatal(err)
	}
	type result struct {
		w   inventory.Written
		err error
	}
	second := make(chan result, 1)
	go func() {
		w, err := write(f.st.Q, apex)
		second <- result{w, err}
	}()
	f.waitLocked(t)
	if err := first.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if r := <-second; r.err != nil || r.w.New {
		t.Fatalf("second writer = %+v %v, want the asset found", r.w, r.err)
	}
	if n := f.count(t, `SELECT count(*) FROM change WHERE kind = 'new_asset'`); n != 1 {
		t.Errorf("%d creations, want one", n)
	}
	// The first wrote unknown, which the second never read: no move to tell.
	if n := f.count(t, `SELECT count(*) FROM change WHERE kind = 'scope_changed'`); n != 0 {
		t.Errorf("%d scope changes from a status nobody read", n)
	}
	if got := f.current(t, "twice.example.com").ScopeStatus; got != scope.InScope {
		t.Errorf("scope %s, want the second writer's in_scope", got)
	}
	f.agree(t, "two writers at once")
}

// waitLocked returns once a session of this test's database waits for
// another's lock.
func (f *fixture) waitLocked(t *testing.T) {
	t.Helper()
	for range 500 {
		if f.count(t, `SELECT count(*) FROM pg_stat_activity WHERE wait_event_type = 'Lock' AND datname = current_database()`) > 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("nothing waited for the first transaction")
}
