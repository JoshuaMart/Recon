//go:build integration

package runs_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/JoshuaMart/recon/internal/inventory"
	"github.com/JoshuaMart/recon/internal/scope"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// PostgreSQL stores no NUL in text or jsonb: one in what a target chose, such
// as a page title, must not cost the whole report.
func TestANULFromATargetDoesNotDropTheReport(t *testing.T) {
	fx := strings.NewReplacer(
		`"title": "API"`, `"title": "A\u0000PI"`,
		`"warnings": []`, `"warnings": ["odd\u0000byte"]`,
	).Replace(string(readFixture(t)))
	f := setup(t, []byte(fx))
	if r := f.recon(t); r.State != "succeeded" {
		t.Fatalf("run = %s: %s", r.State, *r.Error)
	}
	svc := current(t, f.st, f.program.ID, "service", "api.example.com:443/tcp")
	if svc.Title == nil || *svc.Title != "API" {
		t.Errorf("title = %v, want API", svc.Title)
	}
}

// A recon never moves an asset toward a death. A host confirmed gone and seen
// again by a recon waits for its verification, and its services with it: they
// must not be taken down again by each recon that sees them.
func TestAReconDoesNotTakeServicesDown(t *testing.T) {
	ctx := context.Background()
	f := setup(t, readFixture(t))
	f.recon(t)
	if _, err := f.st.Pool.Exec(ctx, `UPDATE asset_current SET lifecycle = 'inactive' WHERE key = 'db.example.com'`); err != nil {
		t.Fatal(err)
	}
	r := f.recon(t)
	var moves int
	if err := f.st.Pool.QueryRow(ctx, `SELECT count(*) FROM change c JOIN asset a ON a.id = c.asset_id
		WHERE a.key = 'db.example.com:5432/tcp' AND c.kind = 'lifecycle_changed' AND c.run_id = $1`, r.ID).Scan(&moves); err != nil {
		t.Fatal(err)
	}
	if moves != 0 {
		t.Errorf("the recon that saw the port open moved its service %d times, want none", moves)
	}
}

// Two writers create the same asset at once: the second waits for the first,
// and must find it created rather than create it again.
func TestTwoWritersOfOneAssetCreateItOnce(t *testing.T) {
	ctx := context.Background()
	f := setup(t)
	now := time.Now().UTC().Truncate(time.Microsecond)
	write := func(q *sqlcgen.Queries, rules ...scope.Rule) (inventory.Written, error) {
		w := &inventory.Writer{Q: q, ProgramID: f.program.ID, Now: now, Classifier: scope.NewClassifier(rules)}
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
		w, err := write(f.st.Q, scope.Rule{Kind: scope.Include, Matcher: scope.Apex, Pattern: "example.com"})
		second <- result{w, err}
	}()
	waitLocked(t, f)
	if err := first.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if r := <-second; r.err != nil || r.w.New {
		t.Fatalf("second writer = %+v %v, want the asset found", r.w, r.err)
	}
	var created int
	_ = f.st.Pool.QueryRow(ctx, `SELECT count(*) FROM change WHERE kind = 'new_asset'`).Scan(&created)
	if got := current(t, f.st, f.program.ID, "fqdn", "twice.example.com"); created != 1 || got.ScopeStatus != "in_scope" {
		t.Errorf("%d creations, scope %s: want one, and the second writer's in_scope", created, got.ScopeStatus)
	}
}

// waitLocked returns once a session waits for another's lock.
func waitLocked(t *testing.T, f *fixture) {
	t.Helper()
	for range 500 {
		var n int
		if err := f.st.Pool.QueryRow(context.Background(), `SELECT count(*) FROM pg_stat_activity WHERE wait_event_type = 'Lock'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n > 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("nothing waited for the first transaction")
}
