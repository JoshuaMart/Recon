//go:build integration

package api

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"
)

func TestARefusedQueryNamesWhatItRefused(t *testing.T) {
	c := newClient(t)
	code, body := c.do("GET", "/api/search?q=techs:nginx", "")
	if code != 400 || body["error"] != "unknown_field" || body["field"] != "techs" || body["suggest"] != "tech" {
		t.Errorf("unknown field = %d %v", code, body)
	}
	if code, body = c.do("GET", "/api/search?q=title:%22x", ""); code != 400 || body["error"] != "syntax_error" || body["position"] == nil {
		t.Errorf("syntax error = %d %v", code, body)
	}
	for _, path := range []string{"/api/search?cursor=nope", "/api/changes?cursor=nope"} {
		c.refused("GET", path, "", 400, "bad_cursor")
	}
}

// An expression PostgreSQL does not read is refused by every read when it is
// typed, not saved to fail at every evaluation.
func TestABadRegexIsRefused(t *testing.T) {
	c := newClient(t)
	const q = "title:/a(?i:b)/"
	for _, path := range []string{"/api/search?q=", "/api/search/facets?q=", "/api/search/export?q=", "/api/changes?q="} {
		c.refused("GET", path+url.QueryEscape(q), "", 400, "bad_value")
	}
	c.refused("POST", "/api/changes/seen", `{"q":"`+q+`"}`, 400, "bad_value")
	c.refused("POST", "/api/saved-searches", `{"name":"x","query":"`+q+`","alert":true}`, 400, "bad_field")
}

func TestSearch(t *testing.T) {
	c := newClient(t)
	c.program("Acme", "https://app.acme.com/portal", "x.other.com")
	page := c.get("/api/search?view=assets&q=apex:acme.com")
	var kinds []string
	for _, r := range rows(t, page, "rows") {
		kinds = append(kinds, r["kind"].(string))
	}
	slices.Sort(kinds)
	if !slices.Equal(kinds, []string{"fqdn", "service", "url"}) || page["query"] != "apex:acme.com" || page["limit"] != float64(50) {
		t.Errorf("kinds = %v in %v", kinds, page)
	}
	facets := c.get("/api/search/facets?view=assets&q=apex:acme.com")["facets"].(map[string]any)
	if got := rows(t, facets, "programs"); len(got) != 1 || got[0]["value"] != "Acme" || got[0]["count"] != float64(3) || got[0]["term"] != "program:Acme" {
		t.Errorf("the programs facet = %v", got)
	}
	fields := c.get("/api/search/fields")
	if !slices.ContainsFunc(rows(t, fields, "fields"), func(f map[string]any) bool { return f["name"] == "tech" }) || len(fields["has"].([]any)) == 0 {
		t.Errorf("fields = %v", fields)
	}
}

// The next cursor walks every row once, over HTTP as in the package.
func TestPagesFollowTheirCursor(t *testing.T) {
	c := newClient(t)
	entries := make([]string, 105)
	for i := range entries {
		entries[i] = fmt.Sprintf("h%d.acme.com", i)
	}
	c.program("Acme", entries...)
	for _, tc := range []struct {
		path, list, key string
		pages           int
	}{
		{"/api/search?view=assets&limit=30&q=host:*.acme.com", "rows", "key", 4},
		{"/api/changes?q=change:new_asset", "changes", "asset_key", 2}, // 100 a page
	} {
		seen := map[string]int{}
		cursor, pages := "", 0
		for pages == 0 || cursor != "" {
			page := c.get(tc.path + "&cursor=" + url.QueryEscape(cursor))
			for _, r := range rows(t, page, tc.list) {
				seen[r[tc.key].(string)]++
			}
			cursor, _ = page["next"].(string)
			if pages++; pages > tc.pages {
				t.Fatalf("%s: more than %d pages", tc.path, tc.pages)
			}
		}
		if pages != tc.pages || len(seen) != len(entries) {
			t.Errorf("%s: %d rows in %d pages, want %d in %d", tc.path, len(seen), pages, len(entries), tc.pages)
		}
		for k, n := range seen {
			if n != 1 {
				t.Errorf("%s: %s came %d times", tc.path, k, n)
			}
		}
	}
}

func TestExportFormats(t *testing.T) {
	c := newClient(t)
	pid := c.program("Acme", "https://app.acme.com/portal", "https://app.acme.com/login", "api.acme.com")
	c.exec(`UPDATE asset_current SET title = '=1+1', status_code = 403, browser_status = 200, browser_title = '@page' WHERE asset_id = $1`, c.asset(pid, "url", "https://app.acme.com/login"))
	export := func(format string) answer {
		t.Helper()
		a := c.send("GET", "/api/search/export?q=kind:url&format="+format, "")
		if a.code != 200 {
			t.Fatalf("%s = %d %s", format, a.code, a.body)
		}
		return a
	}

	if a := export("urls"); a.header.Get("Content-Type") != "text/plain; charset=utf-8" || !slices.Equal(sortedLines(a.body), []string{"https://app.acme.com/login", "https://app.acme.com/portal"}) {
		t.Errorf("urls = %q", a.body)
	}
	// Two URLs of one host: one line.
	if a := export("hosts"); a.body != "app.acme.com\n" {
		t.Errorf("hosts = %q", a.body)
	}
	for _, format := range []string{"json", ""} {
		a := export(format)
		var keys []string
		for _, line := range sortedLines(a.body) {
			var r struct{ Kind, Key string }
			if err := json.Unmarshal([]byte(line), &r); err != nil || r.Kind != "url" {
				t.Errorf("json line %q: %v", line, err)
			}
			keys = append(keys, r.Key)
		}
		if a.header.Get("Content-Type") != "application/x-ndjson" || len(keys) != 2 {
			t.Errorf("format %q = %v", format, keys)
		}
	}

	a := export("csv")
	table, err := csv.NewReader(strings.NewReader(a.body)).ReadAll()
	if err != nil || len(table) != 3 || a.header.Get("Content-Type") != "text/csv" {
		t.Fatalf("csv = %q, %v", a.body, err)
	}
	for _, line := range table[1:] {
		row := map[string]string{}
		for i, name := range table[0] {
			row[name] = line[i]
		}
		if row["kind"] != "url" || row["url"] != row["key"] || row["program"] != "Acme" {
			t.Errorf("csv row = %v", row)
		}
		// The title is the target's: a spreadsheet must not run it.
		if row["key"] == "https://app.acme.com/login" && (row["title"] != "'=1+1" || row["status"] != "403" || row["page_title"] != "'@page" || row["page_status"] != "200") {
			t.Errorf("csv row = %v", row)
		}
	}

	// Refused before the body starts: an empty 200 would read as an empty inventory.
	c.refused("GET", "/api/search/export?format=urls&q=techs:nginx", "", 400, "unknown_field")
	c.refused("GET", "/api/search/export?format=xml", "", 400, "bad_field")
}

// The count is the one of the file, whatever is left out of it.
func TestExportLeavesOutWhatIsAsked(t *testing.T) {
	c := newClient(t)
	c.program("Acme", "http://app.acme.com/portal", "https://app.acme.com/portal", "https://app.acme.com/login")
	for omit, want := range map[string]int{"": 3, "twins": 2} {
		a := c.send("GET", "/api/search/export?format=urls&q=kind:url&omit="+omit, "")
		if got := sortedLines(a.body); a.code != 200 || len(got) != want {
			t.Errorf("omit=%s: %d %v, want %d lines", omit, a.code, got, want)
		}
		if n := c.get("/api/search/export/count?q=kind:url&omit=" + omit); n["urls"] != float64(want) || n["all"] != float64(3) {
			t.Errorf("omit=%s: counted %v, want %d of 3", omit, n, want)
		}
	}
	for _, path := range []string{"/api/search/export", "/api/search/export/count"} {
		c.refused("GET", path+"?omit=garbage", "", 400, "bad_field")
		c.refused("GET", path+"?q=techs:nginx", "", 400, "unknown_field")
	}
}

func sortedLines(s string) []string {
	l := strings.Split(strings.TrimSuffix(s, "\n"), "\n")
	slices.Sort(l)
	return l
}
