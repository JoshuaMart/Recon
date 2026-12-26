//go:build integration

package api

import (
	"encoding/json"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JoshuaMart/recon/internal/fingerprint"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

func TestDeclaringSaysWhatBecameOfEachEntry(t *testing.T) {
	c := newClient(t)
	pid := c.program("Acme")
	got := rows(t, c.ok("POST", "/api/programs/"+pid+"/assets", `{"entries":["a.acme.com","x.other.com","not a host","a.acme.com"]}`), "entries")
	if len(got) != 4 || got[0]["created"] != true || got[0]["scope"] != "in_scope" ||
		got[1]["scope"] == "in_scope" || got[2]["error"] == nil || got[2]["created"] != false || got[3]["created"] != false {
		t.Errorf("entries = %v", got)
	}
	// Somebody typed it in to see what it exposes: a full now. What is out of
	// scope is never probed.
	if at := c.current(c.asset(pid, "fqdn", "a.acme.com")).NextFullAt; at == nil || !at.Before(time.Now().Add(-24*time.Hour)) {
		t.Errorf("next full at %v, want it ahead of any backlog", at)
	}
	if at := c.current(c.asset(pid, "fqdn", "x.other.com")).NextFullAt; at != nil {
		t.Errorf("out of scope, its next full is at %v", at)
	}
}

func TestProbeNow(t *testing.T) {
	c := newClientWith(t, func(d *Deps) { d.Verification = true })
	pid := c.program("Acme", "a.acme.com", "x.other.com", "192.0.2.1")
	c.rule(pid, "include", "cidr", "192.0.2.0/24")
	a := c.asset(pid, "fqdn", "a.acme.com")
	if r := c.ok("POST", "/api/assets/"+a+"/probe", ""); r["queued"] != true || r["host"] != "a.acme.com" {
		t.Errorf("in scope = %v", r)
	}
	// First in line: before any host overdue for a day, not merely due now.
	if at := c.current(a).NextFullAt; at == nil || !at.Before(time.Now().Add(-24*time.Hour)) {
		t.Errorf("next full at %v, want before any backlog", at)
	}
	for _, tc := range []struct{ kind, key, reason string }{
		{"fqdn", "x.other.com", "the host is out of scope, archived, or its program is not active"},
		{"ip", "192.0.2.1", "only named hosts are verified"},
	} {
		if r := c.ok("POST", "/api/assets/"+c.asset(pid, tc.kind, tc.key)+"/probe", ""); r["queued"] != false || r["reason"] != tc.reason {
			t.Errorf("%s = %v, want %q", tc.key, r, tc.reason)
		}
	}
}

func TestProbeWithVerificationOff(t *testing.T) {
	c := newClient(t)
	a := c.asset(c.program("Acme", "a.acme.com"), "fqdn", "a.acme.com")
	before := c.current(a).NextFullAt
	if r := c.ok("POST", "/api/assets/"+a+"/probe", ""); r["queued"] != false || r["reason"] != "verification is disabled" {
		t.Errorf("probe = %v", r)
	}
	if at := c.current(a).NextFullAt; at == nil || !at.Equal(*before) {
		t.Errorf("next full moved from %v to %v", before, at)
	}
}

// A render that will not happen says why, rather than let the caller wait.
func TestRenderNow(t *testing.T) {
	c := newClient(t)
	pid := c.program("Acme", "https://app.acme.com/portal")
	keys := map[string]string{"fqdn": "app.acme.com", "service": "app.acme.com:443/tcp", "url": "https://app.acme.com/portal"}
	const answered = `UPDATE asset_current SET http_state = 'ok' WHERE kind = 'service'`
	for _, tc := range []struct {
		name, kind string
		given      []string
		reason     string // empty when it is queued
	}{
		{"a name", "fqdn", []string{answered}, "only web services and declared URLs are rendered"},
		{"a silent service", "service", nil, "the service has not answered HTTP yet"},
		{"a URL on a silent service", "url", nil, "the service has not answered HTTP yet"},
		{"out of scope", "service", []string{answered, `UPDATE asset_current SET scope_status = 'out_of_scope'`}, "the asset is out of scope"},
		{"archived", "url", []string{answered, `UPDATE asset_current SET lifecycle = 'archived'`}, "the asset is archived"},
		{"a paused program", "service", []string{answered, `UPDATE program SET state = 'paused'`}, "the program is not active"},
		{"a URL of a paused program", "url", []string{answered, `UPDATE program SET state = 'paused'`}, "the program is not active"},
		{"a service that answered", "service", []string{answered}, ""},
		{"a URL whose service answered", "url", []string{answered}, ""},
	} {
		c.exec(`UPDATE program SET state = 'active'`)
		c.exec(`UPDATE asset_current SET scope_status = 'in_scope', lifecycle = 'active', http_state = NULL, next_render_at = NULL, render_priority = 0`)
		for _, sql := range tc.given {
			c.exec(sql)
		}
		id := c.asset(pid, tc.kind, keys[tc.kind])
		r := c.ok("POST", "/api/assets/"+id+"/render", "")
		cur := c.current(id)
		if tc.reason != "" {
			if r["queued"] != false || r["reason"] != tc.reason || cur.NextRenderAt != nil {
				t.Errorf("%s = %v, due at %v, want %q", tc.name, r, cur.NextRenderAt, tc.reason)
			}
			continue
		}
		// Asked for by hand, it passes every burst.
		if r["queued"] != true || cur.NextRenderAt == nil || cur.NextRenderAt.After(time.Now()) || cur.RenderPriority != 2 {
			t.Errorf("%s = %v, due at %v with priority %d", tc.name, r, cur.NextRenderAt, cur.RenderPriority)
		}
	}
}

// Storage is not a file browser: a file is served when a row names it, and only
// as an image. The page is a target's, so a browser must never read HTML in it.
func TestScreenshots(t *testing.T) {
	dir := fingerprint.Dir{Root: t.TempDir()}
	c := newClientWith(t, func(d *Deps) { d.Storage = dir })
	id := c.asset(c.program("Acme", "https://app.acme.com/"), "url", "https://app.acme.com/")
	for key, data := range map[string]string{"full.jpg": "full", "thumb.jpg": "thumb", "orphan.jpg": "orphan", "notes.txt": "notes"} {
		if err := dir.Put(t.Context(), key, []byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	for i, keys := range [][2]string{{"notes.txt", "lost.jpg"}, {"full.jpg", "thumb.jpg"}} {
		if err := c.st.Q.InsertScreenshot(t.Context(), sqlcgen.InsertScreenshotParams{
			AssetID: uuid.MustParse(id), Key: keys[0], ThumbKey: keys[1], Bytes: 4, Width: 1280, Height: 720, Now: now.Add(time.Duration(i) * time.Minute),
		}); err != nil {
			t.Fatal(err)
		}
	}

	last := rows(t, c.get("/api/assets/"+id+"/screenshots"), "screenshots")[0]
	for field, want := range map[string]string{"url": "full", "thumbnail_url": "thumb"} {
		a := c.send("GET", last[field].(string), "")
		if a.code != 200 || a.body != want {
			t.Errorf("%s = %d %q, want %q", last[field], a.code, a.body, want)
		}
		for h, want := range map[string]string{
			"Content-Type": "image/jpeg", "X-Content-Type-Options": "nosniff",
			"Content-Security-Policy": "default-src 'none'", "Cache-Control": "private, max-age=31536000, immutable",
		} {
			if got := a.header.Get(h); got != want {
				t.Errorf("%s: %s = %q, want %q", last[field], h, got, want)
			}
		}
	}
	for name, key := range map[string]string{"no row names it": "orphan.jpg", "not an image": "notes.txt", "its file is gone": "lost.jpg"} {
		t.Run(name, func(t *testing.T) { c.refused("GET", "/api/screenshots/"+key, "", 404, "not_found") })
	}
	// Without a browser there is no storage to read.
	serveStore(t, c.st, nil).refused("GET", "/api/screenshots/full.jpg", "", 404, "not_found")
}

func TestAnAssetsPage(t *testing.T) {
	c := newClient(t)
	pid := c.program("Acme", "https://app.acme.com/portal")
	service := c.asset(pid, "service", "app.acme.com:443/tcp")
	c.exec(`UPDATE asset_current SET headers = '{"server": "nginx"}' WHERE asset_id = $1`, service)
	c.exec(`INSERT INTO asset_tech (asset_id, name, category, version_raw, proof) VALUES ($1, 'Nginx', 'Web servers', '1.24', '{"header": "server"}')`, service)
	c.exec(`INSERT INTO change (asset_id, program_id, kind, before, after, at) VALUES ($1, $2, 'title_changed', '"old"', '"new"', now() + interval '1 hour')`, service, pid)

	c.exec(`UPDATE asset_current SET status_code = 403, title = 'Refused', browser_status = 200, browser_title = 'Portal' WHERE key = 'https://app.acme.com/portal'`)

	a := c.get("/api/assets/" + service)
	asset := a["asset"].(map[string]any)
	if asset["discovery_source"] != "manual" || asset["parent_id"] != c.asset(pid, "fqdn", "app.acme.com") {
		t.Errorf("asset = %v", asset)
	}
	if children := rows(t, a, "children"); len(children) != 1 || children[0]["key"] != "https://app.acme.com/portal" ||
		children[0]["page_status"] != float64(200) || children[0]["page_title"] != "Portal" {
		t.Errorf("children = %v", children)
	}
	if a["triage"].(map[string]any)["state"] != "new" {
		t.Errorf("triage of an asset nobody opened = %v", a["triage"])
	}
	// A jsonb column left as bytes would come out in base64.
	if h, _ := a["current"].(map[string]any)["headers"].(map[string]any); h["server"] != "nginx" {
		t.Errorf("headers = %v, want them as JSON", a["current"].(map[string]any)["headers"])
	}
	techs := rows(t, a, "technologies")
	if len(techs) != 1 || techs[0]["version"] != "1.24" {
		t.Fatalf("technologies = %v", techs)
	}
	if p, _ := techs[0]["proof"].(map[string]any); p["header"] != "server" {
		t.Errorf("proof = %v, want it as JSON", techs[0]["proof"])
	}
	if ch := rows(t, c.get("/api/assets/"+service+"/changes"), "changes"); ch[0]["kind"] != "title_changed" || ch[0]["before"] != "old" || ch[0]["after"] != "new" {
		t.Errorf("changes = %v, want the last first and its values as JSON", ch)
	}
}

// A value five programs share, or nobody else has, links nothing. The ones that
// link something come first.
func TestPivots(t *testing.T) {
	c := newClient(t)
	var hosts []string
	for _, name := range []string{"P1", "P2", "P3", "P4", "P5"} {
		hosts = append(hosts, c.asset(c.program(name, "a.acme.com"), "fqdn", "a.acme.com"))
	}
	c.exec(`UPDATE asset_current SET cookie_names = '{PHPSESSID}'`)
	c.exec(`UPDATE asset_current SET favicon_hash = 'icon' WHERE asset_id = ANY($1)`, hosts[:2])
	c.exec(`UPDATE asset_current SET script_hashes = '{shared}' WHERE asset_id = ANY($1)`, hosts[:4])
	c.exec(`UPDATE asset_current SET script_hashes = '{alone,shared}' WHERE asset_id = $1`, hosts[0])

	var got struct{ Pivots []pivot }
	if err := json.Unmarshal([]byte(c.send("GET", "/api/assets/"+hosts[0], "").body), &got); err != nil {
		t.Fatal(err)
	}
	want := []pivot{
		{Kind: "script", Value: "shared", Others: 3, Programs: 4, Query: "script:shared"},
		{Kind: "favicon", Value: "icon", Others: 1, Programs: 2, Query: "favicon:icon"},
		{Kind: "cookie", Value: "PHPSESSID", Others: 4, Programs: 5, Generic: true, Query: "cookie:PHPSESSID"},
		{Kind: "script", Value: "alone", Others: 0, Programs: 1, Generic: true, Query: "script:alone"},
	}
	if !slices.Equal(got.Pivots, want) {
		t.Errorf("pivots = %+v\nwant %+v", got.Pivots, want)
	}
	// Following one finds the others it counted, and the asset itself.
	for _, p := range got.Pivots {
		if found := rows(t, c.get("/api/search?view=assets&q="+url.QueryEscape(p.Query)), "rows"); len(found) != p.Others+1 {
			t.Errorf("%s finds %d assets, want %d", p.Query, len(found), p.Others+1)
		}
	}
}

func TestTriage(t *testing.T) {
	c := newClient(t)
	id := c.asset(c.program("Acme", "a.acme.com", "b.acme.com"), "fqdn", "a.acme.com")
	path := "/api/assets/" + id + "/triage"
	got := c.ok("PATCH", path, `{"state":"interesting","tags":["IDOR"," idor ","todo"],"seen":true}`)
	if tags, _ := got["tags"].([]any); got["state"] != "interesting" || !slices.Equal(tags, []any{"idor", "todo"}) || got["seen_at"] == nil {
		t.Errorf("triage = %v", got)
	}
	c.refused("PATCH", path, `{"state":"loved"}`, 400, "bad_field")
	if found := rows(t, c.get("/api/search?view=assets&q=triage:interesting%20tag:idor"), "rows"); len(found) != 1 || found[0]["asset_id"] != id {
		t.Errorf("searching it = %v", found)
	}
}

// Two triage edits in flight both land: one marks the asset seen, the other
// tags it.
func TestConcurrentTriageEditsBothLand(t *testing.T) {
	c := newClient(t)
	id := c.asset(c.program("Acme", "a.acme.com"), "fqdn", "a.acme.com")
	path := "/api/assets/" + id + "/triage"
	for i := range 10 {
		c.together(
			func() { c.do("PATCH", path, `{"tags":["todo"]}`) },
			func() { c.do("PATCH", path, `{"note":"look at /admin"}`) },
		)
		tr := c.get("/api/assets/" + id)["triage"].(map[string]any)
		if tags, _ := tr["tags"].([]any); len(tags) != 1 || tr["note"] != "look at /admin" {
			t.Fatalf("round %d, one edit erased the other: %v", i, tr)
		}
		c.ok("PATCH", path, `{"tags":[],"note":""}`)
	}
}
