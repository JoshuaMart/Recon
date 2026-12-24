//go:build integration

package api

import (
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JoshuaMart/recon/internal/fingerprint"
	"github.com/JoshuaMart/recon/internal/render"
	"github.com/JoshuaMart/recon/internal/store"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

const unknownID = "0190b7c4-0000-7000-8000-000000000000"

// Nothing checks the origin of a GET, so none may write: every one of them
// answers on a database that refuses writes.
func TestNoGETWrites(t *testing.T) {
	c := newClient(t)
	pid := c.program("Acme", "a.acme.com")
	asset := c.asset(pid, "fqdn", "a.acme.com")
	run := c.ok("POST", "/api/wildcards/"+c.wildcards()["acme.com"]+"/recon", "")["run_id"].(string)
	dir := fingerprint.Dir{Root: t.TempDir()}
	if err := dir.Put(t.Context(), "page.jpg", []byte("x")); err != nil {
		t.Fatal(err)
	}
	c.exec(`INSERT INTO screenshot (asset_id, key, thumb_key, phash, bytes, width, height, taken_at) VALUES ($1, 'page.jpg', 'page.jpg', 0, 1, 1, 1, now())`, asset)

	ro, err := store.Open(t.Context(), c.st.Pool.Config().ConnString()+"&default_transaction_read_only=on")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(ro.Close)
	if _, err := ro.Pool.Exec(t.Context(), `UPDATE program SET name = 'x'`); err == nil {
		t.Fatal("the database takes writes: this test proves nothing")
	}
	reader := serveStore(t, ro, func(d *Deps) {
		d.Storage = dir
		d.Sync = fakeSync{}
		d.Render = func() render.Status { return render.Status{Healthy: true} }
		d.CT = func() bool { return true }
	})
	ids := map[string]string{"programs": pid, "assets": asset, "runs": run}
	for _, r := range routes(t) {
		if r.method != "GET" || r.job || strings.HasSuffix(r.path, "/") {
			continue
		}
		path := strings.ReplaceAll(r.path, "{key}", "page.jpg")
		path = strings.ReplaceAll(path, "{id}", ids[strings.Split(path, "/")[2]])
		if a := reader.send("GET", path, ""); a.code != 200 {
			t.Errorf("GET %s = %d %s", path, a.code, a.body)
		}
	}
}

// A malformed id answers as an unknown one, whatever the route.
func TestUnknownAndMalformedIDsAnswer404(t *testing.T) {
	c := newClient(t)
	// What the routes that read their body first need to get to the id.
	bodies := map[string]string{
		"POST /api/programs/{id}/rules":  `{"kind":"include","matcher":"apex","pattern":"acme.com"}`,
		"POST /api/programs/{id}/assets": `{"entries":["a.acme.com"]}`,
		"PATCH /api/wildcards/{id}":      `{"ct_watch":true}`,
	}
	for _, r := range routes(t) {
		if r.job || !strings.Contains(r.path, "{") {
			continue
		}
		for _, id := range []string{unknownID, "not-an-id"} {
			path := strings.NewReplacer("{id}", id, "{rule}", id, "{key}", id).Replace(r.path)
			c.refused(r.method, path, bodies[r.method+" "+r.path], 404, "not_found")
		}
	}
	c.refused("PATCH", "/api/programs/"+c.program("Acme")+"/rules/"+unknownID, `{"close":true}`, 404, "not_found")
}

// The interface walks these lists: a null would break the page of a new
// instance.
func TestAnEmptyInstanceAnswersEmptyLists(t *testing.T) {
	c := newClient(t)
	for path, names := range map[string][]string{
		"/api/programs":       {"programs"},
		"/api/wildcards":      {"wildcards"},
		"/api/runs":           {"runs"},
		"/api/search":         {"rows"},
		"/api/changes":        {"changes"},
		"/api/saved-searches": {"saved_searches"},
		"/api/notifications":  {"notifications", "channels"},
		"/api/activity":       {"runs", "problems"},
	} {
		body := c.get(path)
		for _, name := range names {
			if l := rows(t, body, name); len(l) != 0 {
				t.Errorf("%s: %s = %v", path, name, l)
			}
		}
	}
}

// components is an instance with a sync, a renderer and the CT feed, whose
// states the test sets.
type components struct {
	*client
	render render.Status
	ct     bool
}

func newComponents(t *testing.T) *components {
	t.Helper()
	w := &components{render: render.Status{Healthy: true, InFlight: 2, Limit: 5}, ct: true}
	w.client = newClientWith(t, func(d *Deps) {
		d.Sync, d.Render, d.CT = fakeSync{}, func() render.Status { return w.render }, func() bool { return w.ct }
	})
	return w
}

func (w *components) syncFailed(at time.Time, why string) {
	w.t.Helper()
	if err := w.st.Q.SyncFailed(w.t.Context(), sqlcgen.SyncFailedParams{Error: why, Now: at}); err != nil {
		w.t.Fatal(err)
	}
}

func (w *components) syncSucceeded(at time.Time) {
	w.t.Helper()
	if err := w.st.Q.SyncSucceeded(w.t.Context(), sqlcgen.SyncSucceededParams{Now: at, Summary: []byte(`{}`)}); err != nil {
		w.t.Fatal(err)
	}
}

func TestHealthOfTheComponents(t *testing.T) {
	w := newComponents(t)
	now := time.Now()
	expect := func(when, status, sync, render, ct string) {
		t.Helper()
		// Always 200 while the database answers: the container is not restarted
		// for a component.
		h := w.get("/api/health")
		if h["status"] != status || h["sync"] != sync || h["render"] != render || h["ct"] != ct {
			t.Errorf("%s: %v, want %s, sync %s, render %s, ct %s", when, h, status, sync, render, ct)
		}
	}
	expect("before the first pass", "ok", "pending", "ok", "ok")
	w.syncFailed(now, "dial scopes.internal: refused")
	expect("the first pass failed", "degraded", "failing", "ok", "ok")
	// Public, it says how and never why.
	if a := w.send("GET", "/api/health", ""); strings.Contains(a.body, "scopes.internal") {
		t.Errorf("health says why: %s", a.body)
	}
	w.syncSucceeded(now.Add(time.Minute))
	expect("a pass succeeded", "ok", "ok", "ok", "ok")
	w.syncFailed(now.Add(2*time.Minute), "refused")
	expect("the last pass failed", "degraded", "failing", "ok", "ok")
	w.syncSucceeded(now.Add(3 * time.Minute))
	w.render.Healthy = false
	expect("the renderer is down", "degraded", "ok", "unreachable", "ok")
	w.render.Healthy, w.ct = true, false
	expect("the feed is cut", "ok", "ok", "ok", "disconnected")
}

func TestHealthOfWhatIsNotConfigured(t *testing.T) {
	h := newClient(t).get("/api/health")
	for _, name := range []string{"sync", "render", "ct"} {
		if h[name] != "disabled" {
			t.Errorf("%s = %v, want disabled", name, h[name])
		}
	}
	if h["status"] != "ok" || h["render_queue"] != nil {
		t.Errorf("health = %v", h)
	}
}

// The depth is what will be rendered: an asset out of scope is due and never is.
func TestTheRenderQueueIsCountedPerPriority(t *testing.T) {
	w := newComponents(t)
	w.program("Acme", "a.acme.com", "b.acme.com", "c.acme.com", "later.acme.com", "x.other.com")
	w.exec(`UPDATE asset_current SET next_render_at = now() - interval '1 minute', render_priority = CASE key WHEN 'a.acme.com' THEN 2 ELSE 0 END`)
	w.exec(`UPDATE asset_current SET next_render_at = now() + interval '1 hour' WHERE key = 'later.acme.com'`)
	want := map[string]any{"high": float64(1), "normal": float64(0), "low": float64(2)}
	if q, _ := w.get("/api/health")["render_queue"].(map[string]any); !maps.Equal(q, want) {
		t.Errorf("health queue = %v, want %v", q, want)
	}
	r := w.get("/api/activity")["renders"].(map[string]any)
	if q, _ := r["queue"].(map[string]any); !maps.Equal(q, want) || r["in_flight"] != float64(2) || r["limit"] != float64(5) || r["state"] != "ok" {
		t.Errorf("renders = %v", r)
	}
}

func TestActivityOfTheComponents(t *testing.T) {
	w := newComponents(t)
	now := time.Now()
	a := w.get("/api/activity")
	if ct := a["ct"].(map[string]any); ct["state"] != "ok" || ct["session"] != nil {
		t.Errorf("ct before its first session = %v", ct)
	}
	for range 2 {
		if _, err := w.st.Q.StartCTSession(t.Context(), now); err != nil {
			t.Fatal(err)
		}
	}
	w.exec(`UPDATE ct_session SET certificates = 7 WHERE id = (SELECT max(id) FROM ct_session)`)
	w.syncFailed(now, "dial scopes.internal: refused")

	// Behind the session, it says why.
	a = w.get("/api/activity")
	if s := a["sync"].(map[string]any); s["state"] != "failing" || s["last_error"] != "dial scopes.internal: refused" || s["last_error_at"] == nil {
		t.Errorf("sync = %v", s)
	}
	if s, _ := a["ct"].(map[string]any)["session"].(map[string]any); s["certificates"] != float64(7) {
		t.Errorf("ct session = %v, want the last one", s)
	}
	w.syncSucceeded(now.Add(time.Minute))
	if s := w.get("/api/activity")["sync"].(map[string]any); s["state"] != "ok" || s["last_error"] != nil || s["last_success_at"] == nil {
		t.Errorf("sync once it works again = %v, want no error left", s)
	}
}

func TestActivityListsRunsAndProblems(t *testing.T) {
	c := newClient(t)
	pid := uuid.MustParse(c.program("Acme"))
	c.ok("POST", "/api/wildcards/"+c.wildcards()["acme.com"]+"/recon", "")
	if _, err := c.st.Q.EnqueueVerification(t.Context(), sqlcgen.EnqueueVerificationParams{
		ProgramID: pid, Stage: "resolve", Targets: []string{"a.acme.com", "b.acme.com"}, Now: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	c.exec(`UPDATE run SET state = 'running', started_at = now() WHERE kind = 'verification'`)
	since, detail := time.Now().Add(-time.Hour), "connection refused"
	for _, h := range []sqlcgen.PutHealthStateParams{{Component: "sync", FailingSince: &since, Detail: &detail}, {Component: "render"}} {
		if err := c.st.Q.PutHealthState(t.Context(), h); err != nil {
			t.Fatal(err)
		}
	}

	a := c.get("/api/activity")
	runs := rows(t, a, "runs")
	if len(runs) != 2 || runs[0]["kind"] != "verification" || runs[0]["targets"] != float64(2) || runs[1]["apex"] != "acme.com" || runs[1]["program"] != "Acme" {
		t.Errorf("runs = %v, want the one in flight first", runs)
	}
	if a["queued"] != float64(1) {
		t.Errorf("queued = %v, want 1", a["queued"])
	}
	// Only what fails now: a component that recovered is not a problem.
	if p := rows(t, a, "problems"); len(p) != 1 || p[0]["component"] != "sync" || p[0]["detail"] != detail {
		t.Errorf("problems = %v", p)
	}
}

func TestSettingsAndNotifications(t *testing.T) {
	c := newClientWith(t, func(d *Deps) {
		d.Settings, d.Channels = map[string]any{"config": map[string]any{"public_url": "http://recon.test"}}, []string{"discord"}
	})
	asset := c.asset(c.program("Acme", "a.acme.com"), "fqdn", "a.acme.com")
	for _, key := range []string{"a.jpg", "b.jpg"} {
		c.exec(`INSERT INTO screenshot (asset_id, key, thumb_key, phash, bytes, width, height, taken_at) VALUES ($1, $2, $2, 0, 1500, 1, 1, now())`, asset, key)
	}
	s := c.get("/api/settings")
	if s["config"].(map[string]any)["public_url"] != "http://recon.test" || !maps.Equal(s["screenshots"].(map[string]any), map[string]any{"count": float64(2), "bytes": float64(3000)}) {
		t.Errorf("settings = %v", s)
	}
	c.exec(`INSERT INTO notification (kind, group_key, title, created_at, due_at) VALUES ('broken', 'x', 'older', now() - interval '1 hour', now()), ('broken', 'x', 'newer', now(), now())`)
	n := c.get("/api/notifications")
	if l := rows(t, n, "notifications"); len(l) != 2 || l[0]["title"] != "newer" || len(n["channels"].([]any)) != 1 {
		t.Errorf("notifications = %v", n)
	}
}
