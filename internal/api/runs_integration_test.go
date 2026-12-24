//go:build integration

package api

import (
	"slices"
	"strings"
	"testing"
)

// wildcards gives each apex its id.
func (c *client) wildcards() map[string]string {
	c.t.Helper()
	out := map[string]string{}
	for _, w := range rows(c.t, c.get("/api/wildcards"), "wildcards") {
		out[w["apex"].(string)] = w["id"].(string)
	}
	return out
}

func (c *client) queuedApexes() []string {
	c.t.Helper()
	var out []string
	for _, r := range rows(c.t, c.get("/api/runs"), "runs") {
		out = append(out, r["apex"].(string))
	}
	slices.Sort(out)
	return out
}

func TestAReconIsQueuedOnce(t *testing.T) {
	c := newClient(t)
	c.program("Acme")
	path := "/api/wildcards/" + c.wildcards()["acme.com"] + "/recon"
	first := c.ok("POST", path, "")
	if first["queued"] != true || first["run_id"] == nil {
		t.Fatalf("first = %v", first)
	}
	again := c.ok("POST", path, "")
	if again["queued"] != false || again["reason"] != "a recon is already queued or running on this wildcard" || again["run_id"] != nil {
		t.Errorf("again = %v", again)
	}
	if got := c.queuedApexes(); !slices.Equal(got, []string{"acme.com"}) {
		t.Errorf("runs = %v, want one", got)
	}
}

// Each recon sends traffic to every host of its wildcard: only what was asked
// is queued, the never scanned first.
func TestTheOldestWildcardsAreQueued(t *testing.T) {
	c := newClient(t)
	pid := c.program("Acme")
	for _, apex := range []string{"old.com", "recent.com", "never.com"} {
		c.rule(pid, "include", "apex", apex)
	}
	c.exec(`UPDATE wildcard SET last_recon_at = now() - CASE apex WHEN 'old.com' THEN interval '30 days' WHEN 'acme.com' THEN interval '2 days' ELSE interval '1 day' END WHERE apex <> 'never.com'`)
	other := c.ok("POST", "/api/programs", `{"name":"Other"}`)["id"].(string)
	c.rule(other, "include", "apex", "other.com")

	got := rows(t, c.ok("POST", "/api/wildcards/recon", `{"oldest":2,"program_id":"`+pid+`"}`), "wildcards")
	ids := c.wildcards()
	if len(got) != 2 || got[0]["wildcard_id"] != ids["never.com"] || got[1]["wildcard_id"] != ids["old.com"] || got[0]["queued"] != true {
		t.Errorf("queued = %v", got)
	}
	if q := c.queuedApexes(); !slices.Equal(q, []string{"never.com", "old.com"}) {
		t.Errorf("runs = %v", q)
	}
	// Without a program, over all of them, those already queued left out.
	c.ok("POST", "/api/wildcards/recon", `{"oldest":1}`)
	if q := c.queuedApexes(); !slices.Equal(q, []string{"never.com", "old.com", "other.com"}) {
		t.Errorf("runs = %v", q)
	}
}

func TestOldestIsBounded(t *testing.T) {
	c := newClient(t)
	c.program("Acme")
	for _, body := range []string{"", `{"oldest":0}`, `{"oldest":-1}`, `{"oldest":501}`} {
		c.refused("POST", "/api/wildcards/recon", body, 400, "bad_field")
	}
	if q := c.queuedApexes(); len(q) != 0 {
		t.Errorf("a refused request queued %v", q)
	}
	c.ok("POST", "/api/wildcards/recon", `{"oldest":500}`)
}

func TestRunPages(t *testing.T) {
	c := newClient(t)
	pid := c.program("Acme")
	run := c.ok("POST", "/api/wildcards/"+c.wildcards()["acme.com"]+"/recon", "")["run_id"].(string)
	c.exec(`UPDATE run SET report_meta = '{"version": "1.2"}', ingest = '{"assets": 3}'`)

	page := c.get("/api/runs/" + run)
	if page["apex"] != "acme.com" || page["kind"] != "recon" || page["trigger"] != "user" || page["report"].(map[string]any)["version"] != "1.2" {
		t.Errorf("the run = %v", page)
	}
	// The report is only on the run's page: the list would weigh megabytes.
	l := rows(t, c.get("/api/runs?program="+pid), "runs")
	if len(l) != 1 || l[0]["id"] != run || l[0]["apex"] != "acme.com" || l[0]["report"] != nil || l[0]["ingest"].(map[string]any)["assets"] != float64(3) {
		t.Errorf("the list = %v", l)
	}
	if l := rows(t, c.get("/api/runs?program="+unknownID), "runs"); len(l) != 0 {
		t.Errorf("another program's runs = %v", l)
	}
	// Ignored, a filter that is not an id would answer everything.
	for _, path := range []string{"/api/runs?program=acme", "/api/wildcards?program=acme", "/api/changes?run=last"} {
		c.refused("GET", path, "", 400, "bad_field")
	}
}

func TestTheCertificateFeedIsSwitchedPerWildcard(t *testing.T) {
	c := newClient(t)
	pid := c.program("Acme")
	c.rule(pid, "include", "apex", "acme.io")
	path := "/api/wildcards/" + c.wildcards()["acme.com"]
	watched := func() string {
		var on []string
		for _, w := range rows(t, c.get("/api/wildcards"), "wildcards") {
			if w["ct_watch"] == true {
				on = append(on, w["apex"].(string))
			}
		}
		slices.Sort(on)
		return strings.Join(on, " ")
	}
	if off := c.ok("PATCH", path, `{"ct_watch":false}`); off["ct_watch"] != false || watched() != "acme.io" {
		t.Errorf("off = %v, watched: %s", off, watched())
	}
	// Empty, it must not read as off or on.
	c.refused("PATCH", path, `{}`, 400, "bad_field")
	if on := c.ok("PATCH", path, `{"ct_watch":true}`); on["ct_watch"] != true || watched() != "acme.com acme.io" {
		t.Errorf("on = %v, watched: %s", on, watched())
	}
}
