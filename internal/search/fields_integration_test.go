//go:build integration

package search_test

import (
	"slices"
	"testing"
	"time"

	"github.com/JoshuaMart/recon/internal/search"
)

// Every field is run on an asset holding what its example asks for, each value
// its own, and on two without: one empty, one never measured. A field that reads
// another column, or that has no compiler, finds the wrong ones. A new field
// needs its value here.
func TestEveryFieldReadsItsColumn(t *testing.T) {
	w := empty(t)
	w.exec(t, `UPDATE program SET platform = 'intigriti' WHERE slug = 'foo'`)
	id := w.host(t, "acme", "api.target.com", map[string]any{
		"kind": "service", "key": "full", "port": 8080, "scheme": "http", "scope_status": "unknown", "lifecycle": "flapping",
		"ips": []string{"10.1.2.3"}, "asn": 13335, "asn_org": "Amazon.com, Inc.", "country": "FR", "cname": []string{"x.azurewebsites.net"},
		"cdn": "cloudflare", "waf": "modsecurity", "status_code": 204, "title": "Admin login", "browser_status": 403, "browser_title": "Console", "server": "nginx/1.24",
		"final_url": "https://api.target.com/login?next=x", "redirect_hosts": []string{"target.okta.com"},
		"headers": `{"x-powered-by": "PHP/8.1"}`, "header_names": []string{"x-powered-by"}, "cookie_names": []string{"JSESSIONID"},
		"script_hashes": []string{"9f86d081884c"}, "favicon_hash": "-1293034", "external_hosts": []string{"widget.intercom.io"},
		"web_sockets": []string{"wss://rt.target.com/"}, "has_robots": true, "has_sitemap": true, "has_llms_txt": true,
		"first_seen": now.Add(-time.Hour), "last_seen": now.Add(-40 * 24 * time.Hour), "last_changed": now.Add(-2 * time.Hour),
	})
	w.exec(t, `UPDATE asset SET discovery_source = 'certstream' WHERE id = $1`, id)
	w.exec(t, `INSERT INTO asset_tech (asset_id, name, category, version_raw, version) VALUES ($1, 'Nginx', 'Web servers', '1.24', '{1,24}')`, id)
	w.exec(t, `INSERT INTO triage (asset_id, state, tags, note) VALUES ($1, 'interesting', '{todo}', 'look')`, id)
	w.exec(t, `INSERT INTO screenshot (asset_id, key, thumb_key, phash, bytes, width, height, taken_at) VALUES ($1, 'k', 't', 0, 1, 1, 1, now())`, id)
	old := now.Add(-90 * 24 * time.Hour)
	w.host(t, "foo", "unknown", map[string]any{"lifecycle": "archived", "first_seen": old})
	empty := w.host(t, "foo", "empty", map[string]any{
		"lifecycle": "archived", "first_seen": old,
		"title": "", "cname": []string{}, "web_sockets": []string{}, "has_robots": false, "has_sitemap": false, "has_llms_txt": false,
	})
	w.exec(t, `INSERT INTO triage (asset_id, note) VALUES ($1, '')`, empty)

	fields, has := search.Fields()
	queries := []string{
		"program:acme", `program:"acme corp"`, "waf:modsecurity", "header:X-Powered-By", "websocket:wss://rt.target.com/",
		"kind:service,url", "last_seen:<" + now.Add(-24*time.Hour).Format(time.DateOnly),
	}
	for _, f := range fields {
		queries = append(queries, f.Example)
	}
	for _, name := range has {
		queries = append(queries, "has:"+name)
	}
	for _, q := range queries {
		if got := w.keys(t, q, search.ViewAssets); !slices.Equal(got, []string{"full"}) {
			t.Errorf("%s = %v, want the asset that has it", q, got)
		}
		// A negation keeps what has no value.
		if got := w.keys(t, "-"+q, search.ViewAssets); !slices.Equal(got, []string{"empty", "unknown"}) {
			t.Errorf("-%s = %v, want the assets that do not", q, got)
		}
	}
}

// selects checks what queries find among hosts named for it.
func selects(t *testing.T, w *world, cases map[string][]string) {
	t.Helper()
	for q, want := range cases {
		got := w.keys(t, q, search.ViewAssets)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%s = %v, want %v", q, got, want)
		}
	}
}

func TestAgesCountBackFromNow(t *testing.T) {
	w := empty(t)
	week := now.Add(-7 * 24 * time.Hour)
	for name, at := range map[string]time.Time{"older": week.Add(-time.Second), "exact": week, "newer": week.Add(time.Second)} {
		w.host(t, "acme", name, map[string]any{"first_seen": at})
	}
	selects(t, w, map[string][]string{
		"first_seen:<7d":     {"newer"},
		"first_seen:7d":      {"newer"},
		"first_seen:<=7d":    {"newer", "exact"},
		"first_seen:>7d":     {"older"},
		"first_seen:>=7d":    {"older", "exact"},
		"first_seen:<1w":     {"newer"},
		"first_seen:<168h":   {"newer"},
		"first_seen:<10080m": {"newer"},
	})
}

func TestADateIsItsDayInUTC(t *testing.T) {
	w := empty(t)
	day := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	for name, at := range map[string]time.Time{
		"before": day.Add(-time.Second), "midnight": day, "evening": day.Add(24*time.Hour - time.Second), "next": day.Add(24 * time.Hour),
	} {
		w.host(t, "acme", name, map[string]any{"first_seen": at})
	}
	selects(t, w, map[string][]string{
		"first_seen:2026-10-01":                   {"midnight", "evening"},
		"first_seen:<2026-10-01":                  {"before"},
		"first_seen:<=2026-10-01":                 {"before", "midnight"}, // a date compared is its midnight
		"first_seen:>2026-10-01":                  {"evening", "next"},
		"first_seen:>=2026-10-02":                 {"next"},
		"first_seen:>2026-10-01T12:00:00Z":        {"evening", "next"},
		`first_seen:<"2026-10-01T02:00:00+02:00"`: {"before"},
	})
}

func TestAddressesAndNetworks(t *testing.T) {
	w := empty(t)
	w.host(t, "acme", "both", map[string]any{"ips": []string{"192.0.2.1", "2001:db8::1"}})
	w.host(t, "acme", "four", map[string]any{"ips": []string{"192.0.3.7"}})
	w.host(t, "acme", "none", nil)
	selects(t, w, map[string][]string{
		"ip:192.0.2.1":        {"both"},
		"ip:::ffff:192.0.2.1": {"both"}, // the same address, written in IPv6
		"ip:192.0.2.0/24":     {"both"},
		"ip:192.0.2.9/24":     {"both"}, // the network of an address
		"ip:192.0.2.0/23":     {"both", "four"},
		"ip:2001:db8::/32":    {"both"},
		"ip:192.0.2.2":        nil,
	})
}

// Only * is a wildcard: what LIKE reads as one is a character like another.
func TestLiteralsAreLiteral(t *testing.T) {
	w := empty(t)
	for name, title := range map[string]string{
		"percent": "100% off", "number": "1000 off", "underscore": "a_b c", "letter": "axb c", "backslash": `C:\dir`,
	} {
		w.host(t, "acme", name+".my_host.test", map[string]any{"title": title})
	}
	w.host(t, "acme", "x.my-host.test", nil)
	selects(t, w, map[string][]string{
		"title:100%*":  {"percent.my_host.test"},
		"title:100*":   {"percent.my_host.test", "number.my_host.test"},
		"title:A_B*":   {"underscore.my_host.test"},
		`title:c:\*`:   {"backslash.my_host.test"},
		`title:"100%"`: nil,
	})
	if got := w.keys(t, "apex:My_Host.test. -title:*0*", search.ViewAssets); len(got) != 3 || slices.Contains(got, "x.my-host.test") {
		t.Errorf("apex with an underscore = %v", got)
	}
}
