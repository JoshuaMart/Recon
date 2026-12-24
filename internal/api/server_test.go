package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/JoshuaMart/recon/internal/ingest"
	"github.com/JoshuaMart/recon/internal/runs"
	"github.com/JoshuaMart/recon/internal/scope"
)

type fakeDB struct{ err error }

func (f fakeDB) Ping(context.Context) error { return f.err }

type fakeSync struct {
	sum scope.Summary
	err error
}

func (f fakeSync) Run(context.Context) (scope.Summary, error) { return f.sum, f.err }

type noJobs struct{}

func (noJobs) Targets(context.Context, uuid.UUID) ([]string, error) { return nil, nil }
func (noJobs) Deliver(context.Context, uuid.UUID, []byte) (ingest.Summary, error) {
	return ingest.Summary{}, nil
}

const uiPage = "<!doctype html>"

// binary is the handler as cmd/recon builds it, without a store: a request that
// gets past the authentication fails.
func binary(t *testing.T, opt func(*Deps)) *httptest.Server {
	t.Helper()
	d := Deps{
		Log: slog.New(slog.DiscardHandler), DB: fakeDB{}, Auth: newTestAuth(t),
		RunJobs: noJobs{}, RunTokens: runs.NewTokens(testKey),
		UI: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, uiPage) }),
	}
	if opt != nil {
		opt(&d)
	}
	srv := httptest.NewUnstartedServer(Handler(d))
	srv.Config.ErrorLog = slog.NewLogLogger(slog.DiscardHandler, slog.LevelError)
	srv.Start()
	t.Cleanup(srv.Close)
	return srv
}

// request answers the status, the content type and the body.
func request(t *testing.T, srv *httptest.Server, method, path, bearer string) (code int, contentType, body string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, srv.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, "", err.Error() // the handler ran and had no store
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, res.Header.Get("Content-Type"), string(b)
}

func TestEveryRouteButThePublicOnesNeedsACredential(t *testing.T) {
	public := map[route]bool{
		{method: "GET", path: "/api/health"}:     true,
		{method: "POST", path: "/api/session"}:   true,
		{method: "DELETE", path: "/api/session"}: true,
		{method: "GET", path: "/"}:               true, // the interface
	}
	srv := binary(t, nil)
	for _, r := range routes(t) {
		if public[r] {
			continue
		}
		path := strings.NewReplacer("{id}", uuid.NewString(), "{rule}", uuid.NewString(), "{key}", "a.jpg").Replace(r.path)
		if code, _, body := request(t, srv, r.method, path, ""); code != http.StatusUnauthorized {
			t.Errorf("%s %s without a credential = %d %s, want 401", r.method, r.path, code, body)
		}
		// A job never holds the API key, so the key does not open its routes.
		if r.job {
			if code, _, body := request(t, srv, r.method, path, testKey); code != http.StatusUnauthorized {
				t.Errorf("%s %s with the API key = %d %s, want 401", r.method, r.path, code, body)
			}
		}
	}
}

// A path the API does not have, or not with that method, is a JSON 404 and
// never the interface's page. Without a credential it does not even say that.
func TestUnknownAPIPathIsNotThePage(t *testing.T) {
	srv := binary(t, nil)
	for _, r := range []route{{method: "GET", path: "/api/typo"}, {method: "POST", path: "/api/health"}, {method: "DELETE", path: "/api/programs/" + uuid.NewString()}} {
		if code, ct, body := request(t, srv, r.method, r.path, testKey); code != http.StatusNotFound || ct != "application/json" || !strings.Contains(body, `"not_found"`) {
			t.Errorf("%s %s = %d %s %s, want a JSON 404", r.method, r.path, code, ct, body)
		}
		if code, _, _ := request(t, srv, r.method, r.path, ""); code != http.StatusUnauthorized {
			t.Errorf("%s %s without a credential = %d, want 401", r.method, r.path, code)
		}
	}
	if code, _, body := request(t, srv, "GET", "/wildcards", ""); code != http.StatusOK || body != uiPage {
		t.Errorf("GET /wildcards = %d %q, want the page", code, body)
	}
}

func TestHealthFollowsTheDatabase(t *testing.T) {
	for _, tc := range []struct {
		db               fakeDB
		code             int
		status, database string
	}{
		{fakeDB{}, http.StatusOK, "ok", "ok"},
		{fakeDB{errors.New("dial db.internal: refused")}, http.StatusServiceUnavailable, "degraded", "unreachable"},
	} {
		srv := binary(t, func(d *Deps) { d.DB = tc.db })
		code, _, body := request(t, srv, "GET", "/api/health", "")
		var got healthResponse
		if err := json.Unmarshal([]byte(body), &got); err != nil {
			t.Fatal(err)
		}
		if code != tc.code || got.Status != tc.status || got.Database != tc.database {
			t.Errorf("health = %d %s, want %d %s", code, body, tc.code, tc.database)
		}
		if strings.Contains(body, "db.internal") {
			t.Errorf("health is public and says why: %s", body)
		}
	}
}

func TestSyncAnswers(t *testing.T) {
	for _, tc := range []struct {
		name string
		sync Syncer
		code int
		want string
	}{
		{"not configured", nil, http.StatusServiceUnavailable, `"sync_disabled"`},
		{"already running", fakeSync{err: scope.ErrRunning}, http.StatusConflict, `"sync_running"`},
		{"refused", fakeSync{err: fmt.Errorf("%w: 9 of 10", scope.ErrSuspicious)}, http.StatusConflict, "9 of 10"},
		{"failed", fakeSync{err: errors.New("503 Service Unavailable")}, http.StatusBadGateway, `"sync_failed"`},
		{"done", fakeSync{sum: scope.Summary{Created: 3}}, http.StatusOK, `"created":3`},
	} {
		srv := binary(t, func(d *Deps) { d.Sync = tc.sync })
		if code, _, body := request(t, srv, "POST", "/api/sync", testKey); code != tc.code || !strings.Contains(body, tc.want) {
			t.Errorf("%s = %d %s, want %d with %s", tc.name, code, body, tc.code, tc.want)
		}
	}
}

// The reason of a failure may name hosts or hold a query: it goes to the log.
func TestAFailureKeepsItsReasonForTheLog(t *testing.T) {
	var log strings.Builder
	s := &server{Deps{Log: slog.New(slog.NewTextHandler(&log, nil))}}
	rec := httptest.NewRecorder()
	s.fail(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/programs", nil), errors.New("dial db.internal: refused"))
	if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "db.internal") {
		t.Errorf("answer = %d %s", rec.Code, rec.Body)
	}
	if !strings.Contains(log.String(), "db.internal") {
		t.Errorf("log = %q, want the reason", log.String())
	}
}
