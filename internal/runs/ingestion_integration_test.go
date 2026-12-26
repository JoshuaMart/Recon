//go:build integration

package runs_test

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/JoshuaMart/recon/internal/ingest"
	"github.com/JoshuaMart/recon/internal/scope"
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

// An exclusion written while a report is being ingested could not see what the
// report was creating.
func TestARuleWrittenDuringIngestionHolds(t *testing.T) {
	ctx := context.Background()
	f := setup(t, readFixture(t))
	var once sync.Once
	f.sched.Rand = func() float64 {
		once.Do(func() {
			if _, err := scope.OpenRule(ctx, f.st.Q, f.program.ID, scope.Rule{Kind: scope.Exclude, Matcher: scope.FQDN, Pattern: "api.example.com"}, "local", nil, time.Now().UTC()); err != nil {
				t.Error(err)
			}
		})
		return 0.5
	}
	f.recon(t)
	got := current(t, f.st, f.program.ID, "fqdn", "api.example.com")
	if got.ScopeStatus != "out_of_scope" || got.NextFullAt != nil || got.NextResolveAt != nil {
		t.Errorf("api = %s, due %v %v", got.ScopeStatus, got.NextResolveAt, got.NextFullAt)
	}
}

// What a recon does not see is not gone: it swept once, on names it had just
// found. Only a verification measures a known service whose port is missing, and
// brings a host's date forward.
func TestAReconMeasuresNoAbsence(t *testing.T) {
	ctx := context.Background()
	closed := strings.NewReplacer(
		`"scan": {"scanned": 32, "open": 1, "refused": 31, "filtered": 0, "unknown": 0},
     "ports": [{"port": 5432, "protocol": "tcp", "state": "open", "addresses": ["10.1.2.3"]}]}`,
		`"scan": {"scanned": 32, "open": 0, "refused": 32, "filtered": 0, "unknown": 0}, "ports": []}`,
		`"status_code": 200, "title": "API"`, `"status_code": 521, "title": "API"`,
	).Replace(string(readFixture(t)))
	f := setup(t, readFixture(t), []byte(closed))
	f.sched.Signatures = []ingest.Signature{{Name: "gone", Statuses: []int{521}}}
	f.sched.Ports = []int{443, 5432}
	f.recon(t)
	// api's service is already failing, which is what a verification hastens.
	if _, err := f.st.Pool.Exec(ctx, `UPDATE asset_current SET lifecycle = 'flapping' WHERE key = 'api.example.com:443/tcp'`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.st.Pool.Exec(ctx, `UPDATE asset_layer SET informative_failures = 1, first_failure_at = now()
		WHERE layer = 'http' AND asset_id = (SELECT id FROM asset WHERE key = 'api.example.com:443/tcp')`); err != nil {
		t.Fatal(err)
	}
	type dates struct{ resolve, full time.Time }
	due := func(key string) dates {
		t.Helper()
		cur := current(t, f.st, f.program.ID, "fqdn", key)
		if cur.NextResolveAt == nil || cur.NextFullAt == nil {
			t.Fatalf("%s due %v %v", key, cur.NextResolveAt, cur.NextFullAt)
		}
		return dates{*cur.NextResolveAt, *cur.NextFullAt}
	}
	api, db := due("api.example.com"), due("db.example.com")

	r := f.recon(t)
	if s := summary(t, r); r.State != "succeeded" || s.Transitions != 0 {
		t.Fatalf("run %s, summary %+v", r.State, s)
	}
	var observed int
	if err := f.st.Pool.QueryRow(ctx, `SELECT count(*) FROM observation o JOIN asset a ON a.id = o.asset_id
		WHERE a.key = 'db.example.com:5432/tcp' AND o.run_id = $1`, r.ID).Scan(&observed); err != nil {
		t.Fatal(err)
	}
	if observed != 0 {
		t.Errorf("a recon wrote %d observations on a service it did not see", observed)
	}
	if got := due("api.example.com"); got != api {
		t.Errorf("a recon moved api's dates from %v to %v", api, got)
	}
	if got := due("db.example.com"); got != db {
		t.Errorf("a recon moved db's dates from %v to %v", db, got)
	}
}

// One entry the scanner garbles, or lists twice, costs that entry.
func TestAReportSurvivesItsBadHosts(t *testing.T) {
	fx := strings.Replace(string(readFixture(t)), `"hosts": [`, `"hosts": [
		{"host": "not a host", "status": "live", "addresses": ["10.1.2.4"]},
		{"host": "db.example.com", "status": "live", "addresses": ["10.1.2.3"]},`, 1)
	// The second copy is what the fixture holds: were it read, db would have ports.
	f := setup(t, []byte(fx))
	r := f.recon(t)
	if r.State != "succeeded" {
		t.Fatalf("run = %s: %s", r.State, *r.Error)
	}
	if s := summary(t, r); s.Invalid != 1 || s.AssetsCreated != 4 {
		t.Errorf("summary = %+v, want 1 invalid and 4 hosts", s)
	}
	if db := current(t, f.st, f.program.ID, "fqdn", "db.example.com"); db.TcpState != nil {
		t.Errorf("db was read twice: tcp %s from its second copy", *db.TcpState)
	}
}

// Without a first date a host is never verified: it needs one whatever the recon
// learned of it, down to a name it only listed.
func TestEveryHostOfAReconGetsAFirstDate(t *testing.T) {
	f := setup(t, readFixture(t))
	f.recon(t)
	for _, key := range []string{"api.example.com", "db.example.com", "mx.example.com", "slow.example.com"} {
		if cur := current(t, f.st, f.program.ID, "fqdn", key); cur.NextResolveAt == nil {
			t.Errorf("%s (%s) has no resolve date", key, cur.Lifecycle)
		}
	}
}

// A second recon sees again what answers it, addresses and services included,
// and not a name that is gone.
func TestAReconSightsWhatAnswers(t *testing.T) {
	ctx := context.Background()
	f := setup(t, readFixture(t))
	f.hold(t, "old.example.com")
	f.recon(t)
	first := current(t, f.st, f.program.ID, "fqdn", "slow.example.com").LastSeen
	f.recon(t)
	for _, tc := range []struct {
		kind, key string
		seen      bool
	}{
		{"fqdn", "api.example.com", true},
		{"ip", "10.1.2.3", true},
		{"service", "db.example.com:5432/tcp", true},
		{"fqdn", "old.example.com", false},
		{"fqdn", "slow.example.com", false},
	} {
		if got := current(t, f.st, f.program.ID, tc.kind, tc.key).LastSeen; got.After(first) != tc.seen {
			t.Errorf("%s: first recon at %s, last seen at %s; seen again: want %v", tc.key, first, got, tc.seen)
		}
	}
	var apart int
	if err := f.st.Pool.QueryRow(ctx, `SELECT count(*) FROM asset a JOIN asset_current c ON c.asset_id = a.id
		WHERE a.last_seen <> c.last_seen OR a.scope_status <> c.scope_status`).Scan(&apart); err != nil {
		t.Fatal(err)
	}
	if apart != 0 {
		t.Errorf("%d assets differ from their current state", apart)
	}
}

// A source left without a key was not asked. One that failed makes the recon
// shorter than it looks, and is counted.
func TestOnlyASourceThatFailedIsCounted(t *testing.T) {
	fx := readFixture(t) // crt ok, chaos skipped_no_key
	failed := strings.Replace(string(fx), `{"name": "crt", "status": "ok"`, `{"name": "crt", "status": "error"`, 1)
	f := setup(t, fx, []byte(failed))
	if s := summary(t, f.recon(t)); s.SourcesFailing != 0 {
		t.Errorf("%d sources failing, want none", s.SourcesFailing)
	}
	if s := summary(t, f.recon(t)); s.SourcesFailing != 1 {
		t.Errorf("%d sources failing, want crt", s.SourcesFailing)
	}
}

// The names of a certificate are what the hosts mentioned are read from: those
// of the last answer, and none once it comes without one.
func TestAServiceKeepsTheNamesOfItsCertificate(t *testing.T) {
	secured := string(readFixture(t))
	const cert = `"tls": {`
	if strings.Count(secured, cert) != 1 {
		t.Fatal("the fixture no longer holds one certificate")
	}
	f := setup(t, []byte(secured), []byte(strings.Replace(secured, cert, `"unused": {`, 1)))
	names := func() []string { return current(t, f.st, f.program.ID, "service", "api.example.com:443/tcp").CertNames }
	f.recon(t)
	if got, want := names(), []string{"api.example.com", "www.example.com"}; !slices.Equal(got, want) {
		t.Errorf("names = %q, want %q", got, want)
	}
	f.recon(t)
	if got := names(); len(got) != 0 {
		t.Errorf("names = %q after an answer without a certificate", got)
	}
}
