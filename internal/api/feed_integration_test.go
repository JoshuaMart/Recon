//go:build integration

package api

import (
	"net/url"
	"slices"
	"testing"
)

func (c *client) feedKeys(params string) []string {
	c.t.Helper()
	out := []string{}
	for _, r := range rows(c.t, c.get("/api/changes?"+params), "changes") {
		out = append(out, r["asset_key"].(string))
	}
	slices.Sort(out)
	return out
}

func TestTheFeedTakesTheLanguage(t *testing.T) {
	c := newClient(t)
	c.program("Acme", "a.acme.com", "b.acme.com")
	if got := c.feedKeys("q=" + url.QueryEscape("change:new_asset host:a.acme.com")); !slices.Equal(got, []string{"a.acme.com"}) {
		t.Errorf("change: and the language together = %v", got)
	}
	if got := c.feedKeys("q=change:port_opened"); len(got) != 0 {
		t.Errorf("change:port_opened = %v", got)
	}
	c.refused("GET", "/api/changes?view=seen", "", 400, "bad_field")
	// change: belongs to the feed: search refuses it rather than ignoring it.
	c.refused("GET", "/api/search?q=change:new_asset", "", 400, "unknown_field")
}

// Marking as seen what a query shows leaves the rest unseen.
func TestMarkingSeenFollowsTheQuery(t *testing.T) {
	c := newClient(t)
	c.program("Acme", "a.acme.com", "b.acme.com")
	unseen := func() any { return c.get("/api/changes/unseen")["unseen"] }
	if n := unseen(); n != float64(2) {
		t.Fatalf("unseen = %v, want 2", n)
	}
	if r := c.ok("POST", "/api/changes/seen", `{"q":"host:a.acme.com"}`); r["assets"] != float64(1) {
		t.Errorf("marked = %v, want 1", r)
	}
	if got := c.feedKeys(""); !slices.Equal(got, []string{"b.acme.com"}) || unseen() != float64(1) {
		t.Errorf("still unseen = %v, counted %v", got, unseen())
	}
	if got := c.feedKeys("view=all"); !slices.Equal(got, []string{"a.acme.com", "b.acme.com"}) {
		t.Errorf("all = %v, want the seen one too", got)
	}
}

func TestSavedSearches(t *testing.T) {
	c := newClient(t)
	s := c.ok("POST", "/api/saved-searches", `{"name":"Old nginx","query":"tech:nginx@<1.25"}`)
	if s["view"] != "services" || s["alert"] != false {
		t.Errorf("created = %v", s)
	}
	path := "/api/saved-searches/" + s["id"].(string)
	c.ok("POST", "/api/saved-searches", `{"name":"Other","query":"port:443"}`)
	for _, tc := range []struct {
		method, path, body string
		code               int
		kind               string
	}{
		{"POST", "/api/saved-searches", `{"name":"Old nginx","query":"port:443"}`, 409, "exists"},
		{"PATCH", path, `{"name":"Other"}`, 409, "exists"},
		{"POST", "/api/saved-searches", `{"query":"port:443"}`, 400, "bad_field"},
		// A query the language refuses would fail every time it is opened.
		{"POST", "/api/saved-searches", `{"name":"Typo","query":"techh:nginx"}`, 400, "bad_field"},
		{"PATCH", path, `{"view":"assets"}`, 400, "bad_field"},
	} {
		c.refused(tc.method, tc.path, tc.body, tc.code, tc.kind)
	}
	if s = c.ok("PATCH", path, `{"alert":true}`); s["alert"] != true || s["query"] != "tech:nginx@<1.25" || s["name"] != "Old nginx" {
		t.Errorf("patched = %v, want the rest kept", s)
	}
	c.ok("DELETE", path, "")
	if l := rows(t, c.get("/api/saved-searches"), "saved_searches"); len(l) != 1 || l[0]["name"] != "Other" {
		t.Errorf("after a delete = %v", l)
	}
	c.refused("DELETE", path, "", 404, "not_found")
}

// Kept, the matches of an alert switched off would be announced as new, or not
// at all, once it is back on.
func TestAnAlertSwitchedOffForgetsItsMatches(t *testing.T) {
	c := newClient(t)
	asset := c.asset(c.program("Acme", "a.acme.com"), "fqdn", "a.acme.com")
	id := c.ok("POST", "/api/saved-searches", `{"name":"Acme","query":"host:a.acme.com","alert":true}`)["id"].(string)
	c.exec(`INSERT INTO saved_search_match (saved_search_id, asset_id, since) VALUES ($1, $2, now())`, id, asset)
	matches := func() (n int) {
		if err := c.st.Pool.QueryRow(t.Context(), `SELECT count(*) FROM saved_search_match`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	c.ok("PATCH", "/api/saved-searches/"+id, `{"name":"Renamed"}`)
	if matches() != 1 {
		t.Error("a new name dropped the matches")
	}
	c.ok("PATCH", "/api/saved-searches/"+id, `{"alert":false}`)
	if matches() != 0 {
		t.Error("the matches were kept")
	}
}

// An evaluation asked for before the commit would not see the alert it is
// about.
func TestAnAlertIsEvaluatedOnceCommitted(t *testing.T) {
	var c *client
	var alerts []int
	c = newClientWith(t, func(d *Deps) {
		d.Evaluate = func() {
			l, err := c.st.Q.AlertingSearches(t.Context())
			if err != nil {
				t.Error(err)
			}
			alerts = append(alerts, len(l))
		}
	})
	path := "/api/saved-searches/" + c.ok("POST", "/api/saved-searches", `{"name":"Nginx","query":"tech:nginx"}`)["id"].(string)
	if len(alerts) != 0 {
		t.Error("a search without an alert asked for an evaluation")
	}
	c.ok("PATCH", path, `{"alert":true}`)
	c.ok("POST", "/api/saved-searches", `{"name":"Apache","query":"tech:apache","alert":true}`)
	c.refused("PATCH", path, `{"view":"assets"}`, 400, "bad_field")
	if !slices.Equal(alerts, []int{1, 2}) {
		t.Errorf("alerts each evaluation saw = %v, want 1 then 2", alerts)
	}
}
