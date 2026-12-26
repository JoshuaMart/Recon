//go:build integration

package runs_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JoshuaMart/recon/internal/api"
	"github.com/JoshuaMart/recon/internal/runs"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// fakeJobs is the platform: it records what it was asked to start and says
// what the test sets about each job.
type fakeJobs struct {
	mu      sync.Mutex
	refusal error
	started [][]string
	states  map[string]runs.JobState
	reads   int
	stopped []string
}

func (f *fakeJobs) Start(_ context.Context, args []string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.refusal != nil {
		return "", f.refusal
	}
	f.started = append(f.started, args)
	return "job-" + string(rune('a'+len(f.started)-1)), nil
}

func (f *fakeJobs) State(_ context.Context, id string) (runs.JobState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads++
	return f.states[id], nil
}

func (f *fakeJobs) Stop(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stopped = append(f.stopped, id)
	return nil
}

func (f *fakeJobs) set(id string, st runs.JobState) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.states[id] = st
}

// seen is how many jobs were started and states read, and which jobs stopped.
func (f *fakeJobs) seen() (started, reads int, stopped []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.started), f.reads, slices.Clone(f.stopped)
}

func (f *fakeJobs) last(t *testing.T) []string {
	t.Helper()
	eventually(t, "a job started", func() bool { n, _, _ := f.seen(); return n > 0 })
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.started[len(f.started)-1]
}

func header(args []string, flag string) string {
	i := slices.Index(args, flag)
	if i < 0 || i+1 >= len(args) {
		return ""
	}
	return args[i+1]
}

// auth is the value of an "Authorization: ..." header argument.
func auth(args []string, flag string) string {
	return strings.TrimPrefix(header(args, flag), "Authorization: ")
}

type jobWorld struct {
	clock  *manualClock
	f      *fixture
	jobs   *fakeJobs
	srv    *httptest.Server
	tokens *runs.Tokens
}

func jobSetup(t *testing.T) *jobWorld {
	t.Helper()
	f := setup(t, readFixture(t))
	jobs := &fakeJobs{states: map[string]runs.JobState{}}
	tokens := runs.NewTokens("0123456789abcdef0123456789abcdef")
	f.sched.Jobs, f.sched.StartJobs, f.sched.JobSlots, f.sched.Tokens = jobs, true, 2, tokens
	f.sched.Grace, f.sched.ReportTimeout = 30*time.Minute, 5*time.Minute
	c := &manualClock{t: time.Now().UTC()}
	f.sched.Now = c.now
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := httptest.NewServer(api.Handler(api.Deps{Log: log, DB: f.st, Store: f.st, RunJobs: f.sched, RunTokens: tokens}))
	t.Cleanup(srv.Close)
	f.sched.CallbackURL = srv.URL
	return &jobWorld{clock: c, f: f, jobs: jobs, srv: srv, tokens: tokens}
}

func (w *jobWorld) do(t *testing.T, method, url, auth string, body []byte) (int, string) {
	t.Helper()
	req, _ := http.NewRequestWithContext(context.Background(), method, url, bytes.NewReader(body))
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	// Bounded: a copy that would wait behind a lock fails the test rather
	// than hanging it.
	res, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

// recon starts a recon as a job, recorded, and returns its run and what the
// job was given.
func (w *jobWorld) recon(t *testing.T) (uuid.UUID, []string) {
	t.Helper()
	id := w.f.queueRecon(t)
	w.f.pass(t)
	waitExternal(t, w, id.String())
	return id, w.jobs.last(t)
}

// later moves the clock past the minute between two reads of the jobs.
func (w *jobWorld) later(d time.Duration) { w.clock.set(w.clock.now().Add(d)) }

func waitExternal(t *testing.T, w *jobWorld, id string) {
	t.Helper()
	eventually(t, "the job's id recorded", func() bool {
		var ext *string
		_ = w.f.st.Pool.QueryRow(context.Background(), `SELECT external_id FROM run WHERE id = $1`, id).Scan(&ext)
		return ext != nil
	})
}

func TestAReconStartsAsAJob(t *testing.T) {
	w := jobSetup(t)
	id, args := w.recon(t)
	if header(args, "-d") != "example.com" || header(args, "--webhook-url") != w.srv.URL+"/runs/"+id.String()+"/report" {
		t.Errorf("args = %v", args)
	}
	if len(w.f.runner.calls()) != 0 {
		t.Error("a recon went to serve while jobs are configured")
	}
	if r := w.f.run(t, id); r.State != "running" || r.Runner != "scaleway" || r.ExternalID == nil || *r.ExternalID != "job-a" {
		t.Errorf("run = %s on %s, job %v", r.State, r.Runner, r.ExternalID)
	}
}

// Each job costs money and sends traffic: the rest waits for a free slot.
func TestJobsStartWithinTheirSlots(t *testing.T) {
	w := jobSetup(t)
	w.f.sched.JobSlots = 1
	first, _ := w.recon(t)
	w.f.exec(t, `INSERT INTO run (program_id, kind, stage, targets, trigger, queued_at) VALUES ($1, 'verification', 'resolve', '{a.example.com}', 'schedule', now())`, w.f.program.ID)
	w.f.pass(t)
	if queued := w.count(t, "queued"); queued != 1 {
		t.Fatalf("%d runs queued with the only slot taken, want 1", queued)
	}
	w.f.exec(t, `UPDATE run SET state = 'succeeded' WHERE id = $1`, first)
	w.f.pass(t)
	if queued := w.count(t, "queued"); queued != 0 {
		t.Errorf("%d runs queued with the slot free again, want 0", queued)
	}
}

func (w *jobWorld) count(t *testing.T, state string) (n int) {
	t.Helper()
	if err := w.f.st.Pool.QueryRow(context.Background(), `SELECT count(*) FROM run WHERE state = $1`, state).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestAJobThePlatformRefusesFailsItsRun(t *testing.T) {
	w := jobSetup(t)
	w.jobs.refusal = errors.New("quota exceeded")
	id := w.f.queueRecon(t)
	w.f.pass(t)
	eventually(t, "the run closed", func() bool { return w.f.run(t, id).State != "running" })
	if r := w.f.run(t, id); r.State != "failed" || *r.Error != "quota exceeded" {
		t.Errorf("run = %s %v", r.State, r.Error)
	}
}

// Without its ID, a job could be neither watched nor stopped at its deadline.
func TestAJobThatCannotBeRecordedIsStopped(t *testing.T) {
	w := jobSetup(t)
	w.f.exec(t, `ALTER TABLE run ADD CONSTRAINT unrecorded CHECK (external_id IS NULL)`)
	id := w.f.queueRecon(t)
	w.f.pass(t)
	eventually(t, "the run closed", func() bool { return w.f.run(t, id).State != "running" })
	if r := w.f.run(t, id); r.State != "failed" || !strings.Contains(*r.Error, "could not be recorded") {
		t.Errorf("run = %s %v", r.State, r.Error)
	}
	if _, _, stopped := w.jobs.seen(); !slices.Equal(stopped, []string{"job-a"}) {
		t.Errorf("stopped = %v, want job-a", stopped)
	}
}

// lockedBuffer is a log written by the scheduler and read by the test.
type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string { l.mu.Lock(); defer l.mu.Unlock(); return l.b.String() }

func TestAJobsTokenStaysOutOfTheLog(t *testing.T) {
	w := jobSetup(t)
	var log lockedBuffer
	w.f.sched.Log = slog.New(slog.NewTextHandler(&log, nil))
	_, args := w.recon(t)
	eventually(t, "the start logged", func() bool { return strings.Contains(log.String(), "job started") })
	token := strings.TrimPrefix(auth(args, "--webhook-header"), "Bearer ")
	if token == "" || strings.Contains(log.String(), token) {
		t.Errorf("token %q in the log: %s", token, log.String())
	}
}

func TestAJobThePlatformCallsFailedClosesItsRun(t *testing.T) {
	w := jobSetup(t)
	id, _ := w.recon(t)
	code := 3
	w.jobs.set("job-a", runs.JobState{Ended: true, Failed: true, Reason: "failed, exit code 3", ExitCode: &code})
	w.later(2 * time.Minute)
	w.f.pass(t)
	if r := w.f.run(t, id); r.State != "failed" || r.Error == nil || !strings.Contains(*r.Error, "exit 3: delivery failed") {
		t.Errorf("run = %s %v", r.State, r.Error)
	}
	if got := w.f.titles(t); len(got) != 1 || !strings.Contains(got[0], "failed") {
		t.Errorf("messages = %v", got)
	}
}

// Its report may still be on its way.
func TestAJobThatSucceededWaitsForItsReport(t *testing.T) {
	w := jobSetup(t)
	id, args := w.recon(t)
	w.jobs.set("job-a", runs.JobState{Ended: true})
	_, before, _ := w.jobs.seen()
	w.later(2 * time.Minute)
	w.f.pass(t)
	if _, reads, _ := w.jobs.seen(); reads != before+1 {
		t.Fatalf("the job was read %d times, want once", reads-before)
	}
	if r := w.f.run(t, id); r.State != "running" {
		t.Fatalf("run = %s before its report", r.State)
	}
	if code, body := w.post(t, args, readFixture(t)); code != 202 {
		t.Errorf("its report = %d %s", code, body)
	}
}

// A pass runs every 5 seconds, and reads one job after the other.
func TestJobsAreReadOnceAMinute(t *testing.T) {
	w := jobSetup(t)
	w.recon(t)
	_, before, _ := w.jobs.seen()
	w.later(time.Minute)
	for range 12 {
		w.f.pass(t)
		w.later(4 * time.Second)
	}
	if _, reads, _ := w.jobs.seen(); reads != before+1 {
		t.Errorf("read %d times within a minute, want once", reads-before)
	}
}

// A job keeps running across a restart of Recon: it is still waited for,
// where a serve call cut by the restart is failed.
func TestARestartKeepsWaitingForJobs(t *testing.T) {
	w := jobSetup(t)
	id, _ := w.recon(t)
	if err := w.f.sched.Recover(context.Background()); err != nil {
		t.Fatal(err)
	}
	if r := w.f.run(t, id); r.State != "running" {
		t.Fatalf("a job's run after a restart = %s, want still running", r.State)
	}
}

func TestAJobPastItsDeadlineIsStoppedAndItsReportRefused(t *testing.T) {
	w := jobSetup(t)
	id, args := w.recon(t)
	w.later(40*time.Minute + time.Second) // the budget and its margin
	w.f.pass(t)
	if r := w.f.run(t, id); r.State != "timed_out" {
		t.Errorf("run = %s", r.State)
	}
	if _, _, stopped := w.jobs.seen(); !slices.Equal(stopped, []string{"job-a"}) {
		t.Errorf("stopped = %v, want job-a", stopped)
	}
	if code, _ := w.post(t, args, readFixture(t)); code != 409 {
		t.Errorf("its report = %d, want 409", code)
	}
	if got := w.f.titles(t); !slices.Equal(got, []string{"*.example.com timed out"}) {
		t.Errorf("messages = %v", got)
	}
}

// CT candidates stay on serve: a job's start would eat their minutes.
func TestCandidatesStayOnServe(t *testing.T) {
	w := jobSetup(t)
	if _, err := w.f.st.Q.EnqueueCandidate(context.Background(), sqlcgen.EnqueueCandidateParams{
		ProgramID: w.f.program.ID, Stage: "resolve", Targets: []string{"new.example.com"}, Now: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	w.f.pass(t)
	waitIdle(t, w.f)
	started, _, _ := w.jobs.seen()
	if calls := w.f.runner.calls(); started != 0 || len(calls) != 1 || len(calls[0].Targets) != 1 {
		t.Fatalf("jobs started %d, serve requests %+v: want the candidate on serve", started, calls)
	}
}

// Back on serve, a job started before is still followed to its end, and new
// runs go to serve.
func TestASwitchBackToServeStillFollowsTheJobs(t *testing.T) {
	w := jobSetup(t)
	id, _ := w.recon(t)
	w.f.sched.StartJobs = false
	w.jobs.set("job-a", runs.JobState{Ended: true, Failed: true, Reason: "failed"})
	w.later(2 * time.Minute)
	w.f.pass(t)
	if r := w.f.run(t, id); r.State != "failed" {
		t.Fatalf("the job started before the switch = %s, want followed to failed", r.State)
	}
	w.f.queueRecon(t)
	w.f.pass(t)
	waitIdle(t, w.f)
	if started, _, _ := w.jobs.seen(); started != 1 || len(w.f.runner.calls()) != 1 {
		t.Fatalf("jobs %d, serve %d: want the new recon on serve", started, len(w.f.runner.calls()))
	}
}

// slowJobs answers a start or a stop once released, and like an HTTP client
// gives up on a context cancelled meanwhile.
type slowJobs struct {
	*fakeJobs
	entered chan struct{}
	release chan struct{}
}

func (s *slowJobs) wait(ctx context.Context) error {
	s.entered <- struct{}{}
	<-s.release
	return ctx.Err()
}

func (s *slowJobs) Start(ctx context.Context, args []string) (string, error) {
	if err := s.wait(ctx); err != nil {
		return "", err
	}
	return s.fakeJobs.Start(ctx, args)
}

func (s *slowJobs) Stop(ctx context.Context, id string) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	return s.fakeJobs.Stop(ctx, id)
}

// Stopping Recon while the platform takes a job must not fail its run: the
// job runs, and its report would be refused.
func TestAShutdownDuringAStartKeepsTheJob(t *testing.T) {
	w := jobSetup(t)
	slow := &slowJobs{fakeJobs: w.jobs, entered: make(chan struct{}, 1), release: make(chan struct{})}
	w.f.sched.Jobs = slow
	id := w.f.queueRecon(t)
	ctx, shutDown := context.WithCancel(context.Background())
	defer shutDown()
	if err := w.f.sched.Pass(ctx); err != nil {
		t.Fatal(err)
	}
	<-slow.entered
	shutDown()
	close(slow.release)
	eventually(t, "the start answered", func() bool {
		r := w.f.run(t, id)
		return r.State != "running" || r.ExternalID != nil
	})
	if r := w.f.run(t, id); r.State != "running" {
		t.Fatalf("run = %s %s, want running: its job was started", r.State, *r.Error)
	}
}

// The run is closed before its job is stopped: a stop given up on is never
// tried again.
func TestAShutdownStillStopsATimedOutJob(t *testing.T) {
	w := jobSetup(t)
	w.recon(t)
	w.later(time.Hour)
	slow := &slowJobs{fakeJobs: w.jobs, entered: make(chan struct{}, 1), release: make(chan struct{})}
	w.f.sched.Jobs = slow
	ctx, shutDown := context.WithCancel(context.Background())
	defer shutDown()
	go func() {
		<-slow.entered
		shutDown()
		close(slow.release)
	}()
	_ = w.f.sched.Pass(ctx) // ends on the cancelled context, after the stop
	if _, _, stopped := w.jobs.seen(); !slices.Equal(stopped, []string{"job-a"}) {
		t.Fatalf("stopped = %v, want job-a", stopped)
	}
}

// A job started before the proxy routes to Recon gets a 404 for its targets,
// and its run is lost: nothing starts until the address has answered once.
func TestJobsWaitForTheCallbackToAnswer(t *testing.T) {
	w := jobSetup(t)
	routed, calls := atomic.Bool{}, atomic.Int32{}
	proxy := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if !routed.Load() {
			http.NotFound(rw, r) // what Traefik answers
			return
		}
		w.srv.Config.Handler.ServeHTTP(rw, r)
	}))
	defer proxy.Close()
	w.f.sched.CallbackURL = proxy.URL + "/"
	id := w.f.queueRecon(t)
	for range 3 {
		w.f.pass(t)
		w.later(5 * time.Second)
	}
	if r := w.f.run(t, id); r.State != "queued" || calls.Load() != 3 {
		t.Fatalf("run = %s after %d calls, want it queued", r.State, calls.Load())
	}
	routed.Store(true)
	w.f.pass(t)
	waitExternal(t, w, id.String())
	// Asked once: a proxy that fails later is the jobs' own retries to handle.
	routed.Store(false)
	w.f.pass(t)
	if calls.Load() != 4 {
		t.Errorf("%d calls, want none after the first answer", calls.Load())
	}
}

// A host that cannot call its own public address must still run its jobs.
func TestJobsStartWhenTheCallbackNeverAnswers(t *testing.T) {
	w := jobSetup(t)
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	w.f.sched.CallbackURL = gone.URL
	id := w.f.queueRecon(t)
	w.f.pass(t)
	w.later(119 * time.Second)
	w.f.pass(t)
	if r := w.f.run(t, id); r.State != "queued" {
		t.Fatalf("run = %s before the wait is over", r.State)
	}
	w.later(time.Second)
	w.f.pass(t)
	waitExternal(t, w, id.String())
}
