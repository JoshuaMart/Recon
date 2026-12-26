package runs

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

func fakeScaleway(t *testing.T, h http.HandlerFunc) *Scaleway {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &Scaleway{Endpoint: srv.URL, Region: "fr-par", JobID: "def-1", Secret: "scw-secret"}
}

func TestStartSendsTheInvocationAsArguments(t *testing.T) {
	var got struct {
		Args []string          `json:"args"`
		Env  map[string]string `json:"environment_variables"`
	}
	s := fakeScaleway(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/serverless-jobs/v1alpha2/regions/fr-par/job-definitions/def-1/start" ||
			r.Header.Get("X-Auth-Token") != "scw-secret" {
			http.Error(w, "unexpected", http.StatusTeapot)
			return
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = w.Write([]byte(`{"job_runs":[{"id":"run-9","state":"queued"}]}`))
	})
	id, err := s.Start(context.Background(), []string{"--stages", "full", "-d", "example.com"})
	if err != nil || id != "run-9" {
		t.Fatalf("start = %q %v", id, err)
	}
	// Arguments only: the environment merges with the definition's, and
	// nothing Recon sends there may shadow the source keys.
	if !slices.Equal(got.Args, []string{"--stages", "full", "-d", "example.com"}) || got.Env != nil {
		t.Fatalf("body = %+v", got)
	}
}

// Recorded without an ID, the job could be neither watched nor stopped.
func TestAStartThatNamesNoJobIsAnError(t *testing.T) {
	for _, answer := range []string{`{"job_runs":[]}`, `{"job_runs":[{"id":""}]}`, `<html>`} {
		s := fakeScaleway(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(answer)) })
		if id, err := s.Start(context.Background(), nil); err == nil {
			t.Errorf("%s = job %q, want an error", answer, id)
		}
	}
}

func TestARefusalIsQuotedWhole(t *testing.T) {
	s := fakeScaleway(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"quota exceeded","type":"quotas_exceeded"}`))
	})
	_, err := s.Start(context.Background(), nil)
	if err == nil || !strings.Contains(err.Error(), "quotas_exceeded") || strings.Contains(err.Error(), "scw-secret") {
		t.Fatalf("err = %v", err)
	}
}

// Only an ending the platform calls bad fails a run. A state it adds one day
// is left to the deadline.
func TestStateReadsTheEnding(t *testing.T) {
	three, zero := 3, 0
	for answer, want := range map[string]JobState{
		`{"state":"running"}`:                                     {},
		`{"state":"something new"}`:                               {},
		`{"state":"succeeded","exit_code":0}`:                     {Ended: true, ExitCode: &zero},
		`{"state":"failed","reason":"exit code 3","exit_code":3}`: {Ended: true, Failed: true, Reason: "failed, exit code 3", ExitCode: &three},
		`{"state":"canceled"}`:                                    {Ended: true, Failed: true, Reason: "canceled"},
		`{"state":"interrupted"}`:                                 {Ended: true, Failed: true, Reason: "interrupted"},
	} {
		var path string
		s := fakeScaleway(t, func(w http.ResponseWriter, r *http.Request) { path = r.URL.Path; _, _ = w.Write([]byte(answer)) })
		got, err := s.State(context.Background(), "run-9")
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s = %+v %v, want %+v", answer, got, err, want)
		}
		if path != "/serverless-jobs/v1alpha2/regions/fr-par/job-runs/run-9" {
			t.Errorf("read at %s", path)
		}
	}
}

// The platform refuses to stop a job that ended, which is what was wanted. Any
// other refusal leaves a job running, and is said.
func TestARefusedStopIsAnErrorUnlessTheJobEnded(t *testing.T) {
	for state, wantErr := range map[string]bool{"succeeded": false, "failed": false, "running": true} {
		s := fakeScaleway(t, func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/stop") {
				w.WriteHeader(http.StatusPreconditionFailed)
				return
			}
			_, _ = w.Write([]byte(`{"state":"` + state + `"}`))
		})
		if err := s.Stop(context.Background(), "x"); (err != nil) != wantErr {
			t.Errorf("a refused stop of a %s job = %v, want an error: %v", state, err, wantErr)
		}
	}
}

func TestCheckRefusesADefinitionThatRetriesOrDiesFirst(t *testing.T) {
	for _, tc := range []struct{ name, def, want string }{
		{"usable", `{"job_timeout":"18000.000000000s","retry_policy":{"max_retries":0}}`, ""},
		{"retries", `{"job_timeout":"18000s","retry_policy":{"max_retries":2}}`, "retries 2"},
		// Longer than the run, but not by the time to start and deliver.
		{"too short", `{"job_timeout":"2100s","retry_policy":{"max_retries":0}}`, "does not outlive"},
		{"no timeout", `{"retry_policy":{"max_retries":0}}`, "does not read as a duration"},
	} {
		s := fakeScaleway(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(tc.def)) })
		err := s.Check(context.Background(), 30*time.Minute)
		if tc.want == "" && err != nil {
			t.Errorf("%s: %v", tc.name, err)
		}
		if tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), ";")) {
			t.Errorf("%s: %v, want %q alone", tc.name, err, tc.want)
		}
	}
}

func TestJobArgsCarryTokensInHeadersOnly(t *testing.T) {
	tokens := NewTokens("0123456789abcdef0123456789abcdef")
	now := time.Date(2026, 10, 24, 12, 0, 0, 0, time.UTC)
	deadline := now.Add(40 * time.Minute)
	s := &Scheduler{Tokens: tokens, CallbackURL: "https://recon.test/", Grace: 30 * time.Minute, ReportTimeout: 5 * time.Minute, Now: func() time.Time { return now }}
	r := sqlcgen.Run{ID: uuid.New(), Deadline: &deadline}

	recon := s.JobArgs(r, Request{Domain: "example.com", Exclude: []string{"admin.example.com"}, Stages: "full", Ports: "80,443", FirstPorts: "80", Timeout: "30m"})
	joined := strings.Join(recon, " ")
	for _, want := range []string{"-d example.com", "--exclude admin.example.com", "--ports 80,443 --first-ports=80 ", "--timeout 30m", "--webhook-url https://recon.test/runs/" + r.ID.String() + "/report", "--webhook-timeout 5m0s --webhook-retries 8"} {
		if !strings.Contains(joined, want) {
			t.Errorf("recon args lack %q: %s", want, joined)
		}
	}
	if strings.Contains(joined, "--targets-url") {
		t.Error("a recon was given a target list")
	}
	header := recon[slices.Index(recon, "--webhook-header")+1]
	tok, _ := strings.CutPrefix(header, "Authorization: Bearer ")
	if tokens.Check(tok, PurposeReport, r.ID, deadline.Add(29*time.Minute)) != nil {
		t.Error("the report token does not last the grace past the deadline")
	}
	if tokens.Check(tok, PurposeTargets, r.ID, now) == nil {
		t.Error("the report token fetches targets")
	}

	verify := strings.Join(s.JobArgs(r, Request{Targets: []string{"a.example.com"}, Stages: "resolve", Ports: "80", Timeout: "30m"}), " ")
	if !strings.Contains(verify, "--targets-url https://recon.test/runs/"+r.ID.String()+"/targets --targets-header Authorization: Bearer ") || strings.Contains(verify, " -d ") {
		t.Errorf("verification args = %s", verify)
	}
	for _, a := range redact(s.JobArgs(r, Request{Targets: []string{"x"}})) {
		if strings.Contains(a, "Bearer") {
			t.Fatalf("redact kept a token: %s", a)
		}
	}
}
