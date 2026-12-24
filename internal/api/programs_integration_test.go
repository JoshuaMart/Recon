//go:build integration

package api

import (
	"strings"
	"testing"
)

func TestAManualProgram(t *testing.T) {
	c := newClient(t)
	p := c.ok("POST", "/api/programs", `{"name":" MSRC ","platform":"Microsoft"}`)
	if p["name"] != "MSRC" || p["origin"] != "manual" || p["platform"] != "microsoft" || p["effective_auto_scan"] != "off" {
		t.Errorf("created = %v", p)
	}
	// Stored, an empty platform would be a platform without a name.
	if p := c.ok("POST", "/api/programs", `{"name":"Acme","platform":" ","auto_scan":"on_new"}`); p["platform"] != nil || p["effective_auto_scan"] != "on_new" {
		t.Errorf("created = %v, want no platform and its own auto scan", p)
	}
}

func TestProgramRefusals(t *testing.T) {
	c := newClient(t)
	path := "/api/programs/" + c.program("Acme")
	before := c.get(path)
	for _, tc := range []struct{ method, path, body, kind string }{
		{"POST", "/api/programs", `{"name":"  "}`, "bad_field"},
		{"POST", "/api/programs", `{"name":"x","auto_scan":"always"}`, "bad_field"},
		{"POST", "/api/programs", `{"name":`, "bad_body"},
		{"PATCH", path, `{"name":" "}`, "bad_field"},
		{"PATCH", path, `{"state":"deleted"}`, "bad_field"},
		{"PATCH", path, `{"auto_scan":"always"}`, "bad_field"},
		{"PATCH", path, `{"auto_scan":3}`, "bad_field"},
		// A typo is an error, not an edit that does nothing.
		{"PATCH", path, `{"colour":"red"}`, "bad_body"},
		{"POST", path + "/assets", `{"entries":[]}`, "bad_field"},
		{"POST", path + "/assets", `{"entries":["a"` + strings.Repeat(`,"a"`, 1000) + `]}`, "bad_field"},
		{"POST", "/api/programs", `{"name":"` + strings.Repeat("a", 1<<20) + `"}`, "bad_body"},
	} {
		c.refused(tc.method, tc.path, tc.body, 400, tc.kind)
	}
	after := c.get(path)
	if after["state"] != before["state"] || after["name"] != before["name"] || after["updated_at"] != before["updated_at"] {
		t.Errorf("a refused edit changed the program: %v, was %v", after, before)
	}
	if n := len(rows(t, c.get("/api/programs"), "programs")); n != 1 {
		t.Errorf("%d programs, want the refused ones not created", n)
	}
}

func TestArchivingAProgramAndBack(t *testing.T) {
	c := newClient(t)
	path := "/api/programs/" + c.program("Acme")
	p := c.ok("PATCH", path, `{"state":"archived","auto_scan":"on_new"}`)
	if p["state"] != "archived" || p["archived_by"] != "user" || p["effective_auto_scan"] != "on_new" {
		t.Errorf("archived = %v", p)
	}
	// Null is the global default again, where an absent field changes nothing.
	p = c.ok("PATCH", path, `{"state":"active"}`)
	if p["archived_by"] != nil || p["auto_scan"] != "on_new" {
		t.Errorf("active again = %v", p)
	}
	if p = c.ok("PATCH", path, `{"auto_scan":null}`); p["auto_scan"] != nil || p["effective_auto_scan"] != "off" {
		t.Errorf("inherited again = %v", p)
	}
}

// A paused program sends no traffic to its targets.
func TestAPausedProgramHasNoDueDates(t *testing.T) {
	c := newClient(t)
	pid := c.program("Acme", "a.acme.com")
	host := c.asset(pid, "fqdn", "a.acme.com")
	if c.current(host).NextFullAt == nil {
		t.Fatal("a declared host has no due date to lose")
	}
	c.ok("PATCH", "/api/programs/"+pid, `{"state":"paused"}`)
	if cur := c.current(host); cur.NextFullAt != nil || cur.NextResolveAt != nil {
		t.Errorf("paused, due at %v and %v", cur.NextFullAt, cur.NextResolveAt)
	}
	c.ok("PATCH", "/api/programs/"+pid, `{"state":"active"}`)
	if c.current(host).NextResolveAt == nil {
		t.Error("active again, it is never verified")
	}
}

// The next sync would put the name back, but the state is the user's.
func TestASyncedProgramKeepsItsName(t *testing.T) {
	c := newClient(t)
	id := c.syncedProgram()
	path := "/api/programs/" + id
	c.refused("PATCH", path, `{"name":"Mine","state":"paused"}`, 409, "owned_by_sync")
	if p := c.get(path); p["state"] != "active" || p["name"] != "Synced" {
		t.Errorf("a refused edit was applied in part: %v", p)
	}
	if p := c.ok("PATCH", path, `{"state":"paused"}`); p["state"] != "paused" {
		t.Errorf("pausing it = %v", p)
	}
}

// syncedProgram is a program as the sync creates it, with synced.com in scope.
func (c *client) syncedProgram() string {
	c.t.Helper()
	var id string
	err := c.st.Pool.QueryRow(c.t.Context(), `WITH p AS (
  INSERT INTO program (origin, platform, slug, name) VALUES ('scopesextractor', 'h1', 'synced', 'Synced') RETURNING id
), r AS (
  INSERT INTO scope_rule (program_id, kind, matcher, pattern, origin, valid_from)
  SELECT id, 'include', 'apex', 'synced.com', 'sync', now() FROM p
) SELECT id::text FROM p`).Scan(&id)
	if err != nil {
		c.t.Fatal(err)
	}
	return id
}

// Two edits of a program in flight both land: every field is written back, so
// each must read the other's.
func TestConcurrentProgramEditsBothLand(t *testing.T) {
	c := newClient(t)
	path := "/api/programs/" + c.program("Acme")
	for i := range 20 {
		c.together(
			func() { c.do("PATCH", path, `{"auto_scan":"on_new"}`) },
			func() { c.do("PATCH", path, `{"state":"paused"}`) },
		)
		got := c.get(path)
		if got["auto_scan"] != "on_new" || got["state"] != "paused" {
			t.Fatalf("round %d, one edit erased the other: %v %v", i, got["auto_scan"], got["state"])
		}
		c.ok("PATCH", path, `{"state":"active","auto_scan":null}`)
	}
}
