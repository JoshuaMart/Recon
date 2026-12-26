//go:build integration

package runs_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JoshuaMart/recon/internal/ingest"
	"github.com/JoshuaMart/recon/internal/inventory"
	"github.com/JoshuaMart/recon/internal/runs"
	"github.com/JoshuaMart/recon/internal/scope"
	"github.com/JoshuaMart/recon/internal/store"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
	"github.com/JoshuaMart/recon/internal/store/storetest"
)

type fakeRunner struct {
	mu       sync.Mutex
	reports  [][]byte
	err      error
	requests []runs.Request
}

func (f *fakeRunner) Run(_ context.Context, req runs.Request) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, req)
	if f.err != nil {
		return nil, f.err
	}
	r := f.reports[0]
	if len(f.reports) > 1 {
		f.reports = f.reports[1:]
	}
	return r, nil
}

// calls is what the runner was asked so far.
func (f *fakeRunner) calls() []runs.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.requests)
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time { c.t = c.t.Add(time.Minute); return c.t }

type fixture struct {
	st       *store.Store
	program  sqlcgen.Program
	wildcard uuid.UUID
	sched    *runs.Scheduler
	runner   *fakeRunner
}

func setup(t *testing.T, reports ...[]byte) *fixture {
	t.Helper()
	ctx := context.Background()
	st := storetest.New(t)
	now := time.Now().UTC().Truncate(time.Microsecond)
	p, err := st.Q.CreateManualProgram(ctx, sqlcgen.CreateManualProgramParams{Name: "Example", Now: now})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []scope.Rule{
		{Kind: scope.Include, Matcher: scope.Apex, Pattern: "example.com"},
		{Kind: scope.Exclude, Matcher: scope.FQDN, Pattern: "admin.example.com"},
		{Kind: scope.Exclude, Matcher: scope.Apex, Pattern: "dev.example.com"},
	} {
		if _, err := scope.OpenRule(ctx, st.Q, p.ID, r, "local", nil, now); err != nil {
			t.Fatal(err)
		}
	}
	ws, err := st.Q.ListWildcards(ctx, sqlcgen.ListWildcardsParams{DefaultAutoScan: "off", ProgramID: &p.ID})
	if err != nil || len(ws) != 1 {
		t.Fatalf("wildcards = %v, %v", ws, err)
	}
	f := &fakeRunner{reports: reports}
	c := &clock{t: time.Date(2026, 10, 2, 0, 0, 0, 0, time.UTC)}
	// The migration creates the partitions from the real month: the fixed
	// clock's month must exist too, as the daily maintenance ensures.
	if err := st.EnsurePartitions(ctx, c.now()); err != nil {
		t.Fatal(err)
	}
	return &fixture{
		st: st, program: p, wildcard: ws[0].ID, runner: f,
		sched: &runs.Scheduler{
			Store: st, Runner: f, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
			Slots: 1, Timeout: 30 * time.Minute, Ports: []int{80, 443}, FirstPorts: []int{443}, Tick: time.Hour, Now: c.now,
		},
	}
}

func readFixture(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("../ingest/testdata/recon.json")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// recon queues a recon, lets the scheduler run it, and returns the finished run.
func (f *fixture) recon(t *testing.T) sqlcgen.Run {
	t.Helper()
	ctx := context.Background()
	r, queued, reason, err := runs.EnqueueRecon(ctx, f.st.Q, f.wildcard, "user", time.Now().UTC())
	if err != nil || !queued {
		t.Fatalf("enqueue: %v %s", err, reason)
	}
	if err := f.sched.Pass(ctx); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		got, err := f.st.Q.GetRun(ctx, r.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.State != "queued" && got.State != "running" {
			return got
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("run did not finish")
	return sqlcgen.Run{}
}

func summary(t *testing.T, r sqlcgen.Run) ingest.Summary {
	t.Helper()
	var s ingest.Summary
	if err := json.Unmarshal(r.Ingest, &s); err != nil {
		t.Fatalf("ingest summary %q: %v", r.Ingest, err)
	}
	return s
}

func current(t *testing.T, st *store.Store, programID uuid.UUID, kind, key string) sqlcgen.AssetCurrent {
	t.Helper()
	assets, err := st.Q.ListProgramAssets(context.Background(), programID)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range assets {
		if a.Kind == kind && a.Key == key {
			c, err := st.Q.GetAssetCurrent(context.Background(), a.ID)
			if err != nil {
				t.Fatal(err)
			}
			return c
		}
	}
	t.Fatalf("no %s asset %q", kind, key)
	return sqlcgen.AssetCurrent{}
}

// edit is a report with each old text replaced: one that is not there would
// leave a test comparing a report with itself.
func edit(t *testing.T, report []byte, oldnew ...string) []byte {
	t.Helper()
	s := string(report)
	for i := 0; i < len(oldnew); i += 2 {
		if !strings.Contains(s, oldnew[i]) {
			t.Fatalf("the report does not hold %s", oldnew[i])
		}
		s = strings.Replace(s, oldnew[i], oldnew[i+1], 1)
	}
	return []byte(s)
}

func TestAReconAsksForItsWildcardWithoutTheExclusions(t *testing.T) {
	f := setup(t, readFixture(t))
	f.recon(t)
	req := f.runner.calls()[0]
	if req.Domain != "example.com" || len(req.Targets) != 0 || req.Stages != "full" || req.Ports != "80,443" || req.FirstPorts != "443" || req.Timeout != "30m0s" {
		t.Errorf("request = %+v", req)
	}
	if strings.Join(req.Exclude, " ") != "*.dev.example.com admin.example.com dev.example.com" {
		t.Errorf("exclusions = %v", req.Exclude)
	}
}

func TestReconFillsTheInventory(t *testing.T) {
	f := setup(t, readFixture(t))
	r := f.recon(t)
	if r.State != "succeeded" {
		t.Fatalf("run = %s: %s", r.State, *r.Error)
	}
	s := summary(t, r)
	if s.OutsidePerimeter != 1 || s.NotReached != 1 || s.ServicesCreated != 3 {
		t.Errorf("summary = %+v", s)
	}
	// fqdn: api, db, mx, slow; ip: 3 addresses; services: api:443, api:80, db:5432
	if s.AssetsCreated != 4 || s.Nonexistent != 1 {
		t.Errorf("hosts created = %d, nonexistent = %d, want 4 and 1", s.AssetsCreated, s.Nonexistent)
	}

	api := current(t, f.st, f.program.ID, "fqdn", "api.example.com")
	if api.Lifecycle != "active" || api.ScopeStatus != "in_scope" || *api.DnsState != "resolving" || *api.Cdn != "cloudflare" {
		t.Errorf("api = %+v", api)
	}
	if got := current(t, f.st, f.program.ID, "fqdn", "mx.example.com"); *got.DnsState != "nodata" {
		t.Errorf("no_answer is nodata: %+v", got)
	}
	svc := current(t, f.st, f.program.ID, "service", "api.example.com:443/tcp")
	if svc.Lifecycle != "active" || *svc.StatusCode != 200 || *svc.FinalUrl != "https://api.example.com/v2" {
		t.Errorf("api:443 = %+v", svc)
	}
	if got := current(t, f.st, f.program.ID, "service", "db.example.com:5432/tcp"); got.Lifecycle != "candidate" {
		t.Errorf("a port with no HTTP answer is a candidate service: %+v", got)
	}
}

// You started it: its wildcard is dated, and one message carries the counts
// and a link to the run's changes.
func TestAFinishedReconIsDatedAndAnnounced(t *testing.T) {
	ctx := context.Background()
	f := setup(t, readFixture(t))
	r := f.recon(t)
	w, err := f.st.Q.GetWildcard(ctx, f.wildcard)
	if err != nil || w.LastReconAt == nil || w.AssetsFound != 4 {
		t.Errorf("wildcard = %+v, %v", w, err)
	}
	ns, err := f.st.Q.RecentNotifications(ctx)
	if err != nil || len(ns) != 1 || ns[0].Kind != "recon_finished" ||
		ns[0].Title != "*.example.com finished: "+strconv.Itoa(summary(t, r).Hosts)+" hosts, 4 new, 3 new services" ||
		ns[0].Link == nil || !strings.HasSuffix(*ns[0].Link, "/changes?run="+r.ID.String()) {
		t.Errorf("notifications = %+v, %v", ns, err)
	}
}

func TestSecondReconIsDeduplicated(t *testing.T) {
	fx := readFixture(t)
	f := setup(t, fx)
	first := summary(t, f.recon(t))
	second := summary(t, f.recon(t))
	if first.ObsWritten == 0 || first.ObsWritten != first.ObsSubmitted {
		t.Errorf("first run = %+v", first)
	}
	if second.ObsSubmitted != first.ObsSubmitted || second.ObsWritten != 0 || second.DedupRate != 1 || second.Changes != 0 {
		t.Errorf("an identical report must only confirm: %+v", second)
	}
}

func TestVolatileFieldsDoNotDefeatDedup(t *testing.T) {
	fx := readFixture(t)
	// Same target, different request: response time, content length, the
	// order of addresses and SANs, the version of the scanner.
	noisy := edit(t, fx,
		`"response_time_ms": 251`, `"response_time_ms": 999`,
		`"content_length": 1533`, `"content_length": 1600`,
		`["93.184.216.35", "93.184.216.34"]`, `["93.184.216.34", "93.184.216.35"]`,
		`["www.example.com", "api.example.com"]`, `["api.example.com", "www.example.com"]`,
		`"version": "1.2.3"`, `"version": "1.3.0"`,
	)
	f := setup(t, fx, noisy)
	f.recon(t)
	if s := summary(t, f.recon(t)); s.ObsWritten != 0 {
		t.Errorf("volatile fields wrote %d observations: %+v", s.ObsWritten, s)
	}
}

func TestChangesAreRecorded(t *testing.T) {
	ctx := context.Background()
	fx := readFixture(t)
	changed := edit(t, fx,
		// db opens 6379 and closes nothing; api's title changes.
		`"scan": {"scanned": 32, "open": 1, "refused": 31, "filtered": 0, "unknown": 0},
     "ports": [{"port": 5432,`,
		`"scan": {"scanned": 32, "open": 2, "refused": 30, "filtered": 0, "unknown": 0},
     "ports": [{"port": 6379, "protocol": "tcp", "state": "open", "addresses": ["10.1.2.3"]}, {"port": 5432,`,
		`"title": "API"`, `"title": "API v3"`,
		// old comes back to life.
		`{"host": "old.example.com", "status": "dead", "reason": "nxdomain", "sources": ["crt"]}`,
		`{"host": "old.example.com", "status": "live", "addresses": ["93.184.216.40"], "sources": ["crt"]}`,
	)
	f := setup(t, fx, changed)
	f.hold(t, "old.example.com")
	f.recon(t)
	r := f.recon(t)

	kinds := map[string]int{}
	rows, err := f.st.Pool.Query(ctx, "SELECT kind FROM change WHERE run_id = $1", r.ID)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			t.Fatal(err)
		}
		kinds[k]++
	}
	if rows.Err() != nil {
		t.Fatal(rows.Err())
	}
	if kinds["port_opened"] != 1 || kinds["http_changed"] != 1 || kinds["lifecycle_changed"] != 1 || kinds["dns_changed"] != 1 {
		t.Errorf("changes = %v", kinds)
	}
	if kinds["new_asset"] != 2 { // the 6379 service and old's address
		t.Errorf("new assets = %d, want 2: %v", kinds["new_asset"], kinds)
	}
}

// hold puts a host in the inventory before any scan.
func (f *fixture) hold(t *testing.T, name string) {
	t.Helper()
	ctx := context.Background()
	c, _, err := inventory.Rules(ctx, f.st.Q, f.program.ID)
	if err != nil {
		t.Fatal(err)
	}
	w := &inventory.Writer{Q: f.st.Q, ProgramID: f.program.ID, Classifier: c, Now: f.sched.Now().UTC().Truncate(time.Microsecond)}
	if d, err := w.Declare(ctx, name, "manual"); err != nil || !d.Created {
		t.Fatalf("declare %s: %+v, %v", name, d, err)
	}
}

// Sources list names gone for years, by the hundred thousand on a large
// perimeter: each one kept would be probed for two weeks. One already known is
// measured, and never declared dead by a recon.
func TestAReconKeepsNoNameThatDoesNotExist(t *testing.T) {
	ctx := context.Background()
	gone := edit(t, readFixture(t), `{"host": "mx.example.com",`,
		`{"host": "held.example.com", "status": "dead", "reason": "nxdomain", "sources": ["crt"]}, {"host": "mx.example.com",`)
	f := setup(t, gone)
	f.hold(t, "held.example.com")
	if _, err := f.st.Pool.Exec(ctx, `UPDATE asset_current SET lifecycle = 'active' WHERE key = 'held.example.com'`); err != nil {
		t.Fatal(err)
	}
	s := summary(t, f.recon(t))
	if s.Nonexistent != 1 || s.Hosts != 6 { // the fixture's, held for old
		t.Errorf("nonexistent = %d, hosts = %d, want 1 and 6", s.Nonexistent, s.Hosts)
	}
	var stored int
	if err := f.st.Pool.QueryRow(ctx, `SELECT count(*) FROM asset WHERE key = 'old.example.com'`).Scan(&stored); err != nil || stored != 0 {
		t.Errorf("a name that does not exist was stored: %d, %v", stored, err)
	}
	if got := current(t, f.st, f.program.ID, "fqdn", "held.example.com"); got.Lifecycle != "active" || got.DnsState == nil || *got.DnsState != "nxdomain" {
		t.Errorf("the known name = %s, dns %v; want it measured and left active", got.Lifecycle, got.DnsState)
	}
}

// The run is still shown as degraded: its live hosts may hide a wildcard.
func TestUncheckedWildcardZonesDoNotKeepDeadNames(t *testing.T) {
	f := setup(t, edit(t, readFixture(t), `"degraded": []`, `"degraded": ["wildcard_zones_capped"]`))
	s := summary(t, f.recon(t))
	if !s.Degraded || s.Nonexistent != 1 {
		t.Errorf("degraded = %v, nonexistent = %d, want true and 1", s.Degraded, s.Nonexistent)
	}
	var stored int
	if err := f.st.Pool.QueryRow(context.Background(), `SELECT count(*) FROM asset WHERE key = 'old.example.com'`).Scan(&stored); err != nil || stored != 0 {
		t.Errorf("a name that does not exist was stored: %d, %v", stored, err)
	}
}

func TestDegradedRunCannotConcludeAbsence(t *testing.T) {
	ctx := context.Background()
	f := setup(t, edit(t, readFixture(t), `"degraded": []`, `"degraded": ["resolvers_unvalidated"]`))
	f.recon(t)
	var outcome string
	if err := f.st.Pool.QueryRow(ctx, `SELECT o.outcome FROM observation o JOIN asset a ON a.id = o.asset_id
		WHERE a.key = 'old.example.com' AND o.layer = 'dns'`).Scan(&outcome); err != nil {
		t.Fatal(err)
	}
	if outcome != "error" {
		t.Errorf("an nxdomain from a degraded run is %q, want error", outcome)
	}
}
