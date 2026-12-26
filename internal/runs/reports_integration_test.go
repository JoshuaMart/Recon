//go:build integration

package runs_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JoshuaMart/recon/internal/runs"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// post delivers a report the way the job was told to.
func (w *jobWorld) post(t *testing.T, args []string, report []byte) (int, string) {
	t.Helper()
	return w.do(t, "POST", header(args, "--webhook-url"), auth(args, "--webhook-header"), report)
}

// verification starts a verification as a job.
func (w *jobWorld) verification(t *testing.T, targets ...string) (uuid.UUID, []string) {
	t.Helper()
	r, err := w.f.st.Q.EnqueueVerification(context.Background(), sqlcgen.EnqueueVerificationParams{
		ProgramID: w.f.program.ID, Stage: "resolve", Targets: targets, Now: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	w.f.pass(t)
	waitExternal(t, w, r.ID.String())
	return r.ID, w.jobs.last(t)
}

func (w *jobWorld) assets(t *testing.T) int {
	t.Helper()
	assets, err := w.f.st.Q.ListProgramAssets(context.Background(), w.f.program.ID)
	if err != nil {
		t.Fatal(err)
	}
	return len(assets)
}

// write writes the next report received, as the loop does.
func (w *jobWorld) write(t *testing.T) bool {
	t.Helper()
	wrote, err := w.f.sched.WriteReport(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return wrote
}

// inbox counts the reports waiting to be written.
func (w *jobWorld) inbox(t *testing.T) (n int) {
	t.Helper()
	if err := w.f.st.Pool.QueryRow(context.Background(), `SELECT count(*) FROM run_report`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// The job is answered before anything is written: it hangs up after a few
// minutes, and a large perimeter takes longer.
func TestAJobsReportIsTakenThenWrittenOnce(t *testing.T) {
	w := jobSetup(t)
	id, args := w.recon(t)
	if code, body := w.post(t, args, readFixture(t)); code != 202 {
		t.Fatalf("report = %d %s", code, body)
	}
	if r := w.f.run(t, id); r.State != "running" || w.assets(t) != 0 || w.inbox(t) != 1 {
		t.Fatalf("run = %s, %d assets, %d reports waiting; want it taken and not written", r.State, w.assets(t), w.inbox(t))
	}
	// FastRecon retries a delivery whose answer it did not get.
	if code, _ := w.post(t, args, readFixture(t)); code != 409 {
		t.Errorf("a second copy before the writing = %d, want 409", code)
	}
	if !w.write(t) {
		t.Fatal("nothing was written")
	}
	if r := w.f.run(t, id); r.State != "succeeded" || summary(t, r).ServicesCreated != 3 || w.inbox(t) != 0 {
		t.Fatalf("run = %s %s, %d reports left", r.State, r.Ingest, w.inbox(t))
	}
	if code, _ := w.post(t, args, readFixture(t)); code != 409 {
		t.Errorf("a second copy after it = %d, want 409", code)
	}
	if w.write(t) {
		t.Error("the report was written twice")
	}
	if got := w.f.titles(t); len(got) != 1 || !strings.Contains(got[0], "finished") {
		t.Errorf("messages = %v, want one", got)
	}
}

// The loop is woken by the report, not by its next tick, an hour away here.
func TestAReportWakesItsWriting(t *testing.T) {
	w := jobSetup(t)
	id, args := w.recon(t)
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); w.f.sched.WriteReports(ctx) }()
	defer func() { stop(); <-done }()
	time.Sleep(50 * time.Millisecond) // the first look, on an empty inbox
	if code, _ := w.post(t, args, readFixture(t)); code != 202 {
		t.Fatalf("report = %d", code)
	}
	eventually(t, "the report written", func() bool { return w.f.run(t, id).State == "succeeded" })
}

// Once its report is here, a run waits for us alone: neither its deadline nor
// what the platform says of the job ends it. An incomplete scan posts its report,
// then ends with an error code.
func TestARunWhoseReportIsHereIsNotEnded(t *testing.T) {
	w := jobSetup(t)
	id, args := w.recon(t)
	if code, _ := w.post(t, args, readFixture(t)); code != 202 {
		t.Fatalf("report = %d", code)
	}
	code := 2
	w.jobs.set("job-a", runs.JobState{Ended: true, Failed: true, Reason: "failed", ExitCode: &code})
	w.later(2 * time.Minute)
	w.f.pass(t)
	w.later(time.Hour)
	w.f.pass(t)
	if r := w.f.run(t, id); r.State != "running" {
		t.Fatalf("run = %s %v with its report waiting", r.State, r.Error)
	}
	w.write(t)
	if r := w.f.run(t, id); r.State != "succeeded" {
		t.Errorf("run = %s", r.State)
	}
}

// A fault of ours must lose nothing, neither the run nor half a report: the
// scan is not done again.
func TestAReportWeFailToWriteIsTriedAgain(t *testing.T) {
	w := jobSetup(t)
	id, args := w.recon(t)
	if code, _ := w.post(t, args, readFixture(t)); code != 202 {
		t.Fatalf("report = %d", code)
	}
	// The services come last: the hosts are written by then.
	w.f.exec(t, `ALTER TABLE asset ADD CONSTRAINT broken CHECK (kind <> 'service')`)
	w.write(t)
	if r := w.f.run(t, id); r.State != "running" || w.assets(t) != 0 || w.inbox(t) != 1 {
		t.Fatalf("run = %s, %d assets, %d reports; want it running, nothing written, the report kept", r.State, w.assets(t), w.inbox(t))
	}
	if w.write(t) {
		t.Error("tried again at once")
	}
	w.f.exec(t, `ALTER TABLE asset DROP CONSTRAINT broken`)
	w.later(time.Minute)
	w.write(t)
	if r := w.f.run(t, id); r.State != "succeeded" || summary(t, r).ServicesCreated != 3 || len(w.f.titles(t)) != 1 {
		t.Errorf("run = %s, messages %v", r.State, w.f.titles(t))
	}
}

// Its wildcard and its slot cannot wait for a report that never goes in.
func TestAReportThatNeverGoesInFailsItsRun(t *testing.T) {
	w := jobSetup(t)
	id, args := w.recon(t)
	if code, _ := w.post(t, args, readFixture(t)); code != 202 {
		t.Fatalf("report = %d", code)
	}
	w.f.exec(t, `ALTER TABLE asset ADD CONSTRAINT broken CHECK (kind <> 'service')`)
	for n := 1; n <= 5; n++ {
		if r := w.f.run(t, id); r.State != "running" {
			t.Fatalf("run = %s before attempt %d", r.State, n)
		}
		if !w.write(t) {
			t.Fatalf("attempt %d was not due", n)
		}
		w.later(16 * time.Minute)
	}
	if r := w.f.run(t, id); r.State != "failed" || !strings.Contains(*r.Error, "could not be written") || w.inbox(t) != 0 {
		t.Errorf("run = %s %v, %d reports left", r.State, r.Error, w.inbox(t))
	}
	if got := w.f.titles(t); len(got) != 1 || !strings.Contains(got[0], "failed") {
		t.Errorf("messages = %v", got)
	}
}

// Restarted during a long writing, Recon starts it over: it is no failure of
// the report, and five restarts must not cost the scan.
func TestAShutdownDuringTheWritingDoesNotCount(t *testing.T) {
	ctx := context.Background()
	w := jobSetup(t)
	id, args := w.recon(t)
	if code, _ := w.post(t, args, readFixture(t)); code != 202 {
		t.Fatalf("report = %d", code)
	}
	tx, err := w.f.st.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// The writing waits behind this lock, until the shutdown.
	if _, err := tx.Exec(ctx, `LOCK TABLE asset IN EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	stopping, stop := context.WithCancel(ctx)
	time.AfterFunc(300*time.Millisecond, stop)
	if _, err := w.f.sched.WriteReport(stopping); err != nil {
		t.Fatalf("a writing cut short: %v", err)
	}
	_ = tx.Rollback(ctx)
	var attempts int
	if err := w.f.st.Pool.QueryRow(ctx, `SELECT attempts FROM run_report`).Scan(&attempts); err != nil || attempts != 0 {
		t.Errorf("attempts = %d, %v; want none counted", attempts, err)
	}
	if !w.write(t) {
		t.Error("not due at the restart")
	}
	if r := w.f.run(t, id); r.State != "succeeded" {
		t.Errorf("run = %s", r.State)
	}
}

// A copy posted while the first is being written is turned away at once: it
// must not wait behind it.
func TestACopyDuringTheWritingIsTurnedAway(t *testing.T) {
	ctx := context.Background()
	w := jobSetup(t)
	id, args := w.recon(t)
	tx, err := w.f.st.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// The transaction of the writing, holding the run.
	if _, err := tx.Exec(ctx, `SELECT 1 FROM run WHERE id = $1 FOR UPDATE`, id); err != nil {
		t.Fatal(err)
	}
	// do gives up on a copy that waits for the lock.
	if code, _ := w.post(t, args, readFixture(t)); code != 409 {
		t.Fatalf("a copy during the writing = %d, want 409", code)
	}
}

// A retry would carry the same document, so the run ends there.
func TestAReportThatCannotBeUsedFailsItsRun(t *testing.T) {
	recon := func(t *testing.T, w *jobWorld) (uuid.UUID, []string) { return w.recon(t) }
	verification := func(t *testing.T, w *jobWorld) (uuid.UUID, []string) { return w.verification(t, "a.example.com") }
	for _, tc := range []struct {
		name   string
		start  func(*testing.T, *jobWorld) (uuid.UUID, []string)
		report []byte
	}{
		{"unreadable", recon, []byte(`{"schema_version": "1.1", "run"`)},
		{"of targets, for a recon", recon, edit(t, readFixture(t), `"input": "domain"`, `"input": "targets"`)},
		// Taken, it would declare a whole perimeter from a run over one host.
		{"of a domain, for a verification", verification, readFixture(t)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := jobSetup(t)
			id, args := tc.start(t, w)
			if code, body := w.post(t, args, tc.report); code != 400 || !strings.Contains(body, "bad_report") {
				t.Errorf("report = %d %s, want 400", code, body)
			}
			if r := w.f.run(t, id); r.State != "failed" || !strings.Contains(*r.Error, "the report is refused") {
				t.Errorf("run = %s %v", r.State, r.Error)
			}
			if n := w.assets(t); n != 0 {
				t.Errorf("%d assets written from it", n)
			}
		})
	}
}

// A job must not be able to exhaust the process reading its report.
func TestAReportOverTheLimitIsRefused(t *testing.T) {
	w := jobSetup(t)
	id, args := w.recon(t)
	if code, _ := w.post(t, args, make([]byte, 64<<20+1)); code != 413 {
		t.Errorf("a report over 64 MB = %d, want 413", code)
	}
	if r := w.f.run(t, id); r.State != "running" {
		t.Errorf("run = %s", r.State)
	}
}

func TestAVerificationJobFetchesItsTargets(t *testing.T) {
	w := jobSetup(t)
	id, args := w.verification(t, "a.example.com", "b.example.com")
	if header(args, "--targets-url") != w.srv.URL+"/runs/"+id.String()+"/targets" {
		t.Fatalf("args = %v", args)
	}
	code, body := w.do(t, "GET", header(args, "--targets-url"), auth(args, "--targets-header"), nil)
	if code != 200 || body != "a.example.com\nb.example.com\n" {
		t.Fatalf("targets = %d %q", code, body)
	}
}

// Each of a job's two tokens opens its own route, and nothing else does.
func TestARunTokenOpensItsOwnRouteOnly(t *testing.T) {
	w := jobSetup(t)
	id, args := w.verification(t, "a.example.com")
	targets, report := auth(args, "--targets-header"), auth(args, "--webhook-header")
	for _, tc := range []struct{ name, method, url, token string }{
		{"no token for the report", "POST", header(args, "--webhook-url"), ""},
		{"a wrong token for the report", "POST", header(args, "--webhook-url"), "Bearer nope"},
		{"the targets token posting a report", "POST", header(args, "--webhook-url"), targets},
		{"no token for the targets", "GET", header(args, "--targets-url"), ""},
		{"the report token fetching targets", "GET", header(args, "--targets-url"), report},
	} {
		if code, _ := w.do(t, tc.method, tc.url, tc.token, readFixture(t)); code != 401 {
			t.Errorf("%s = %d, want 401", tc.name, code)
		}
	}
	if r := w.f.run(t, id); r.State != "running" {
		t.Errorf("run = %s after refused calls", r.State)
	}
}

// A job that starts late, after its run was closed, is given nothing to scan.
func TestAClosedRunGivesNoTargets(t *testing.T) {
	w := jobSetup(t)
	id, args := w.verification(t, "a.example.com")
	w.f.exec(t, `UPDATE run SET state = 'timed_out' WHERE id = $1`, id)
	if code, body := w.do(t, "GET", header(args, "--targets-url"), auth(args, "--targets-header"), nil); code != 409 {
		t.Errorf("targets = %d %q, want 409", code, body)
	}
}

// A valid token is not enough: the run must be a job's, running, and a list of
// targets one it has.
func TestJobRoutesRefuseTheOtherRuns(t *testing.T) {
	w := jobSetup(t)
	call := func(id uuid.UUID, p runs.Purpose) int {
		t.Helper()
		method, path := "GET", "/targets"
		if p == runs.PurposeReport {
			method, path = "POST", "/report"
		}
		code, _ := w.do(t, method, w.srv.URL+"/runs/"+id.String()+path, "Bearer "+w.tokens.Mint(p, id, time.Now().Add(time.Hour)), readFixture(t))
		return code
	}
	id, _ := w.recon(t)
	if code := call(id, runs.PurposeTargets); code != 404 {
		t.Errorf("the targets of a recon = %d, want 404", code)
	}
	if code := call(uuid.New(), runs.PurposeReport); code != 404 {
		t.Errorf("a report for no run = %d, want 404", code)
	}
	// Its report is the answer to the call that is still open.
	w.f.exec(t, `UPDATE run SET runner = 'serve'`)
	if code := call(id, runs.PurposeReport); code != 404 {
		t.Errorf("a report for a run on serve = %d, want 404", code)
	}
	if r := w.f.run(t, id); r.State != "running" || w.assets(t) != 0 {
		t.Errorf("run = %s, %d assets after refused calls", r.State, w.assets(t))
	}
}
