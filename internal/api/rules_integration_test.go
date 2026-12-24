//go:build integration

package api

import (
	"fmt"
	"slices"
	"sync"
	"testing"
)

// together runs fs at once and waits for them.
func (c *client) together(fs ...func()) {
	var wg sync.WaitGroup
	for _, f := range fs {
		wg.Go(f)
	}
	wg.Wait()
}

// inForce lists the patterns of a program's open rules.
func (c *client) inForce(program string) []string {
	c.t.Helper()
	var out []string
	for _, r := range rows(c.t, c.get("/api/programs/"+program), "rules") {
		if r["in_force"] == true {
			out = append(out, r["pattern"].(string))
		}
	}
	slices.Sort(out)
	return out
}

// An edit is a close and an open: the history keeps both versions.
func TestEditingARuleKeepsItsHistory(t *testing.T) {
	c := newClient(t)
	pid := c.ok("POST", "/api/programs", `{"name":"MSRC"}`)["id"].(string)
	path := "/api/programs/" + pid
	rule := c.ok("POST", path+"/rules", `{"kind":"include","matcher":"apex","pattern":"*.Microsoft.com"}`)
	if rule["pattern"] != "microsoft.com" || rule["origin"] != "local" {
		t.Fatalf("opened = %v", rule)
	}
	id := rule["id"].(string)
	if edited := c.ok("PATCH", path+"/rules/"+id, `{"pattern":"azure.com"}`); edited["pattern"] != "azure.com" || edited["matcher"] != "apex" || edited["id"] == id {
		t.Fatalf("edited = %v", edited)
	}
	full := c.get(path)
	if n := len(rows(t, full, "rules")); n != 2 || !slices.Equal(c.inForce(pid), []string{"azure.com"}) {
		t.Errorf("rules = %v", full["rules"])
	}
	// The wildcard of the closed one is kept too, inactive.
	active := map[string]any{}
	for _, w := range rows(t, full, "wildcards") {
		active[w["apex"].(string)] = w["active"]
	}
	if len(active) != 2 || active["microsoft.com"] != false || active["azure.com"] != true {
		t.Errorf("wildcards = %v", active)
	}
	if ws := rows(t, c.get("/api/wildcards"), "wildcards"); len(ws) != 1 || ws[0]["apex"] != "azure.com" {
		t.Errorf("the list without the inactive ones = %v", ws)
	}
	if ws := rows(t, c.get("/api/wildcards?inactive=true"), "wildcards"); len(ws) != 2 {
		t.Errorf("the list with the inactive ones = %v", ws)
	}
}

// Closing a rule takes its hosts out of scope at once: nothing is sent to them
// after the answer.
func TestClosingARuleLeavesItsHosts(t *testing.T) {
	c := newClient(t)
	pid := c.program("Acme", "a.acme.com")
	host := c.asset(pid, "fqdn", "a.acme.com")
	if cur := c.current(host); cur.ScopeStatus != "in_scope" || cur.NextFullAt == nil {
		t.Fatalf("before = %s, due at %v", cur.ScopeStatus, cur.NextFullAt)
	}
	rule := rows(t, c.get("/api/programs/"+pid), "rules")[0]["id"].(string)
	path := "/api/programs/" + pid + "/rules/" + rule
	closed := c.ok("PATCH", path, `{"close":true}`)
	if closed["id"] != rule || closed["in_force"] != false || closed["valid_to"] == nil || closed["inventory"].(map[string]any)["reclassified"] != float64(1) {
		t.Errorf("closed = %v", closed)
	}
	if cur := c.current(host); cur.ScopeStatus == "in_scope" || cur.NextFullAt != nil || cur.NextResolveAt != nil {
		t.Errorf("after = %s, due at %v and %v", cur.ScopeStatus, cur.NextFullAt, cur.NextResolveAt)
	}
	c.refused("PATCH", path, `{"close":true}`, 409, "rule_closed")
	c.refused("PATCH", path, `{"note":"x"}`, 409, "rule_closed")
}

func TestRefusedRuleWritesChangeNothing(t *testing.T) {
	c := newClient(t)
	pid := c.program("Acme")
	path := "/api/programs/" + pid + "/rules"
	rule := path + "/" + rows(t, c.get("/api/programs/"+pid), "rules")[0]["id"].(string)

	other := c.program("Other")
	foreign := path + "/" + rows(t, c.get("/api/programs/"+other), "rules")[0]["id"].(string)

	synced := c.syncedProgram()
	syncedRule := "/api/programs/" + synced + "/rules/" + rows(t, c.get("/api/programs/"+synced), "rules")[0]["id"].(string)

	for _, tc := range []struct {
		method, path, body string
		code               int
		kind               string
	}{
		{"POST", path, `{"kind":"include","matcher":"apex","pattern":"*.ACME.com"}`, 409, "rule_already_open"},
		{"POST", path, `{"kind":"include","matcher":"regex","pattern":"x"}`, 400, "bad_rule"},
		{"PATCH", rule, `{"pattern":"not a name"}`, 400, "bad_rule"},
		{"PATCH", rule, `{"pattern":"acme.com"}`, 400, "no_change"},
		// Close and edit at once: which was meant is not known.
		{"PATCH", rule, `{"close":true,"pattern":"acme.io"}`, 400, "bad_body"},
		{"PATCH", rule, `{"close":true,"note":"done"}`, 400, "bad_body"},
		{"PATCH", foreign, `{"close":true}`, 404, "not_found"},
		// The next sync would put it back.
		{"PATCH", syncedRule, `{"close":true}`, 409, "owned_by_sync"},
		{"PATCH", syncedRule, `{"pattern":"mine.com"}`, 409, "owned_by_sync"},
	} {
		c.refused(tc.method, tc.path, tc.body, tc.code, tc.kind)
	}
	for id, want := range map[string]string{pid: "acme.com", other: "acme.com", synced: "synced.com"} {
		if got := c.inForce(id); !slices.Equal(got, []string{want}) {
			t.Errorf("rules in force = %v, want %s alone", got, want)
		}
	}
}

// The note of a rule says nothing of its scope: its wildcard stays the same,
// with its history.
func TestEditingANoteKeepsTheWildcard(t *testing.T) {
	c := newClient(t)
	path := "/api/programs/" + c.program("Acme")
	before := c.get(path)
	rule, wildcard := rows(t, before, "rules")[0]["id"], rows(t, before, "wildcards")[0]["id"]
	edited := c.ok("PATCH", path+"/rules/"+rule.(string), `{"note":"ask first"}`)
	if edited["id"] != rule || edited["note"] != "ask first" {
		t.Errorf("edited = %v", edited)
	}
	if ws := rows(t, c.get(path), "wildcards"); len(ws) != 1 || ws[0]["id"] != wildcard || ws[0]["active"] != true {
		t.Errorf("wildcards = %v, want %v alone", ws, wildcard)
	}
}

// Two edits of a rule in flight: the second finds it closed. Going on, it would
// open another rule beside the first one's.
func TestConcurrentRuleEditsLeaveOneRule(t *testing.T) {
	c := newClient(t)
	pid := c.program("Acme")
	for i := range 20 {
		path := "/api/programs/" + pid + "/rules/" + c.rule(pid, "include", "fqdn", fmt.Sprintf("r%d.acme.com", i))
		var a, b int
		c.together(
			func() { a, _ = c.do("PATCH", path, fmt.Sprintf(`{"pattern":"a%d.acme.com"}`, i)) },
			func() { b, _ = c.do("PATCH", path, fmt.Sprintf(`{"pattern":"b%d.acme.com"}`, i)) },
		)
		if min(a, b) != 200 || max(a, b) != 409 {
			t.Fatalf("round %d: answers %d and %d, want one 200 and one 409", i, a, b)
		}
		// The apex, and one rule per round.
		if n := len(c.inForce(pid)); n != i+2 {
			t.Fatalf("round %d: %d rules in force, want %d", i, n, i+2)
		}
	}
}
