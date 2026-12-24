//go:build integration

package main

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/JoshuaMart/recon/internal/store"
	"github.com/JoshuaMart/recon/internal/store/storetest"
)

const apiKey = "0123456789abcdef0123456789abcdef"

// configure sets the environment of a process on st, and nothing else: no
// outside service unless the test sets one.
func configure(t *testing.T, st *store.Store) {
	t.Helper()
	t.Setenv("RECON_API_KEY", apiKey)
	t.Setenv("RECON_DATABASE__URL", st.Pool.Config().ConnString())
	t.Setenv("RECON_GEOIP_DIR", t.TempDir())
}

// output is what a running process logs, read while it writes.
type output struct {
	mu sync.Mutex
	b  strings.Builder
}

func (o *output) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.b.Write(p)
}

func (o *output) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.b.String()
}

// serving is `recon serve` in this process.
type serving struct {
	t    *testing.T
	url  string
	stop context.CancelFunc
	done chan error
	log  *output
}

// start runs `recon serve` and waits until it answers.
func start(t *testing.T) *serving {
	t.Helper()
	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close()
	t.Setenv("RECON_HTTP__ADDR", addr)

	ctx, stop := context.WithCancel(context.Background())
	s := &serving{t: t, url: "http://" + addr, stop: stop, done: make(chan error, 1), log: &output{}}
	go func() { s.done <- run(ctx, []string{"serve"}, s.log) }()
	t.Cleanup(s.end)
	s.wait("an answer", func() bool {
		return run(t.Context(), []string{"healthcheck", "-url", s.url + "/api/health"}, io.Discard) == nil
	})
	return s
}

// end asks the process to stop, as a signal does, and waits for it.
func (s *serving) end() {
	s.t.Helper()
	if s.stop == nil {
		return
	}
	// A connection dialed and never used would hold the server 5 seconds.
	http.DefaultClient.CloseIdleConnections()
	s.stop()
	s.stop = nil
	select {
	case err := <-s.done:
		if err != nil {
			s.t.Errorf("serve ended with %v, want a clean stop\n%s", err, s.log)
		}
	case <-time.After(30 * time.Second):
		s.t.Fatalf("serve does not stop\n%s", s.log)
	}
}

func (s *serving) wait(what string, ok func() bool) {
	s.t.Helper()
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if ok() {
			return
		}
		select {
		case err := <-s.done:
			s.stop = nil
			s.t.Fatalf("serve ended waiting for %s: %v\n%s", what, err, s.log)
		default:
		}
	}
	s.t.Fatalf("no %s\n%s", what, s.log)
}

func (s *serving) get(path string) map[string]any {
	s.t.Helper()
	req, err := http.NewRequestWithContext(s.t.Context(), http.MethodGet, s.url+path, nil)
	if err != nil {
		s.t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil || res.StatusCode != http.StatusOK {
		s.t.Fatalf("GET %s = %d, %v", path, res.StatusCode, err)
	}
	return out
}

func TestMigrate(t *testing.T) {
	st := storetest.New(t)
	configure(t, st)
	exists := func() (ok bool) {
		if err := st.Pool.QueryRow(t.Context(), `SELECT to_regclass('program') IS NOT NULL`).Scan(&ok); err != nil {
			t.Fatal(err)
		}
		return ok
	}
	for range 100 { // more than there are migrations
		if !exists() {
			break
		}
		if err := run(t.Context(), []string{"migrate", "down"}, io.Discard); err != nil {
			t.Fatalf("down: %v", err)
		}
	}
	var out strings.Builder
	if err := run(t.Context(), []string{"migrate", "status"}, &out); err != nil || exists() || !strings.Contains(out.String(), "pending") {
		t.Errorf("status = %s, %v, want it to change nothing", out.String(), err)
	}
	if err := run(t.Context(), []string{"migrate", "up"}, io.Discard); err != nil || !exists() {
		t.Errorf("up = %v", err)
	}
	for _, args := range [][]string{{"migrate"}, {"migrate", "sideways"}, {"migrate", "up", "down"}} {
		if err := run(t.Context(), args, io.Discard); err == nil || !strings.Contains(err.Error(), "usage:") {
			t.Errorf("%v = %v, want the usage", args, err)
		}
	}
}

// Alone, the binary migrates, settles what the last process left, answers, and
// a signal ends it without an error.
func TestServeStartsAndStops(t *testing.T) {
	st := storetest.New(t)
	configure(t, st)
	var cut string
	if err := st.Pool.QueryRow(t.Context(), `WITH p AS (INSERT INTO program (origin, name) VALUES ('manual', 'Acme') RETURNING id)
INSERT INTO run (program_id, kind, stage, trigger, state, targets, queued_at, started_at)
SELECT id, 'verification', 'resolve', 'schedule', 'running', '{a.acme.com}', now(), now() FROM p RETURNING id::text`).Scan(&cut); err != nil {
		t.Fatal(err)
	}
	if err := run(t.Context(), []string{"migrate", "down"}, io.Discard); err != nil {
		t.Fatal(err)
	}

	s := start(t)
	if h := s.get("/api/health"); h["status"] != "ok" || h["sync"] != "disabled" || h["render"] != "disabled" || h["ct"] != "disabled" {
		t.Errorf("health = %v", h)
	}
	if r := s.get("/api/runs/" + cut); r["state"] != "failed" {
		t.Errorf("a run cut by the restart = %v, want failed", r["state"])
	}
	s.end()
	var status strings.Builder
	if err := run(t.Context(), []string{"migrate", "status"}, &status); err != nil || strings.Contains(status.String(), "pending") {
		t.Errorf("migrations after serve = %s, %v, want none pending", status.String(), err)
	}
}

// chrome is a browser without a page: it says where its websocket is, and takes
// every command.
func chrome(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/json/version" {
		_, _ = io.WriteString(w, `{"webSocketDebuggerUrl":"ws://localhost/devtools/browser/1"}`)
		return
	}
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer func() { _ = conn.CloseNow() }()
	for {
		var command struct {
			ID int64 `json:"id"`
		}
		if wsjson.Read(r.Context(), conn, &command) != nil {
			return
		}
		if wsjson.Write(r.Context(), conn, map[string]any{"id": command.ID, "result": map[string]any{}}) != nil {
			return
		}
	}
}

// Each brick configured reaches the API, and its loop runs.
func TestServeWiresWhatIsConfigured(t *testing.T) {
	scopes := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-KEY") != "scopes-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = io.WriteString(w, `{"count":1,"scopes":[{"slug":"acme","platform":"h1","program_name":"Acme","value":"*.acme.test","type":"web","is_in_scope":true}]}`)
	}))
	defer scopes.Close()
	// It answers FastRecon's health, and is no websocket.
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, `{"version":"1.0.0"}`) }))
	defer other.Close()
	browser := httptest.NewServer(http.HandlerFunc(chrome))
	defer browser.Close()

	st := storetest.New(t)
	configure(t, st)
	for name, value := range map[string]string{
		"SCOPES_EXTRACTOR__URL": scopes.URL, "SCOPES_EXTRACTOR__API_KEY": "scopes-key",
		"FASTRECON__URL": other.URL, "FASTRECON__API_TOKEN": "fastrecon-token",
		"RENDER__BROWSERS": browser.URL, "SCREENSHOTS__DIR": t.TempDir(),
		"CT__URL":             "ws" + strings.TrimPrefix(other.URL, "http"),
		"NOTIFY__DISCORD_URL": other.URL + "/discord-token",
	} {
		t.Setenv("RECON_"+name, value)
	}
	s := start(t)
	s.wait("first pass of the loops", func() bool {
		h := s.get("/api/health")
		return h["sync"] == "ok" && h["render"] == "ok"
	})
	if h := s.get("/api/health"); h["ct"] != "disconnected" || h["status"] != "ok" {
		t.Errorf("health = %v", h)
	}
	if p, _ := s.get("/api/programs")["programs"].([]any); len(p) != 1 || p[0].(map[string]any)["name"] != "Acme" {
		t.Errorf("programs = %v, want the synced one", p)
	}
	if c, _ := s.get("/api/notifications")["channels"].([]any); len(c) != 1 || c[0] != "discord" {
		t.Errorf("channels = %v", c)
	}
	settings, err := json.Marshal(s.get("/api/settings"))
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{apiKey, "scopes-key", "fastrecon-token", "discord-token", storetest.Password} {
		if strings.Contains(string(settings), secret) || strings.Contains(s.log.String(), secret) {
			t.Errorf("%s is in the settings or the log", secret)
		}
	}
	s.end()
}
