//go:build integration

package search_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JoshuaMart/recon/internal/search"
)

func (w *world) search(t *testing.T, req search.Request) search.Page {
	t.Helper()
	req.Now = now
	page, err := search.Search(context.Background(), w.st.Pool, req)
	if err != nil {
		t.Fatalf("%+v: %v", req, err)
	}
	return page
}

// export lists what a request exports, in order.
func (w *world) export(t *testing.T, req search.Request, light bool) []search.Row {
	t.Helper()
	req.Now = now
	var rows []search.Row
	if err := search.Export(context.Background(), w.st.Pool, req, search.ExportOptions{Light: light}, func(r search.Row) error { rows = append(rows, r); return nil }); err != nil {
		t.Fatalf("%+v: %v", req, err)
	}
	return rows
}

// Pages hold every row once, newest first, although many were seen at the same
// time.
func TestPagesWalkEverythingOnce(t *testing.T) {
	w := setup(t)
	for _, view := range []string{search.ViewServices, search.ViewHosts, search.ViewAssets} {
		all := w.search(t, search.Request{View: view, Limit: 500}).Rows
		var walked []search.Row
		req := search.Request{View: view, Limit: 3}
		for {
			page := w.search(t, req)
			walked = append(walked, page.Rows...)
			if len(page.Rows) > 3 || len(walked) > len(all) {
				t.Fatalf("%s: a page of %d, %d rows walked of %d", view, len(page.Rows), len(walked), len(all))
			}
			if page.Next == "" {
				break
			}
			req.Cursor = page.Next
		}
		if !slices.EqualFunc(walked, all, func(a, b search.Row) bool { return a.AssetID == b.AssetID }) {
			t.Errorf("%s: paging walked %d rows, a single page has %d, or in another order", view, len(walked), len(all))
		}
		if !slices.IsSortedFunc(all, func(a, b search.Row) int { return b.FirstSeen.Compare(a.FirstSeen) }) {
			t.Errorf("%s: not newest first", view)
		}
	}
}

// A cursor of one walk would restart or skip in another.
func TestACursorBelongsToItsWalk(t *testing.T) {
	w := setup(t)
	ctx := context.Background()
	services := w.search(t, search.Request{Limit: 1}).Next
	if services == "" {
		t.Fatal("one page holds everything")
	}
	for _, cursor := range []string{services, "nope", "c2VydmljZXN8eHx5"} {
		if _, err := search.Search(ctx, w.st.Pool, search.Request{View: search.ViewHosts, Cursor: cursor, Limit: 1, Now: now}); !errors.Is(err, search.ErrBadCursor) {
			t.Errorf("%q in the hosts view: %v", cursor, err)
		}
		if _, err := search.Feed(ctx, w.st.Pool, search.FeedRequest{Cursor: cursor, Limit: 1, Now: now}); !errors.Is(err, search.ErrBadCursor) {
			t.Errorf("%q in the feed: %v", cursor, err)
		}
	}
}

// -kind:url asks for services without the URLs, not for everything else.
func TestNegatedKindKeepsTheView(t *testing.T) {
	w := empty(t)
	w.host(t, "acme", "host", nil)
	w.host(t, "acme", "service", map[string]any{"kind": "service"})
	w.host(t, "acme", "url", map[string]any{"kind": "url"})
	for q, want := range map[string][]string{
		"":                      {"service", "url"},
		"-kind:url":             {"service"},
		"-(kind:url OR port:1)": {"service"},
		"kind:fqdn":             {"host"},
		"-(-kind:fqdn)":         {"host"},
	} {
		if got := w.keys(t, q, search.ViewServices); !slices.Equal(got, want) {
			t.Errorf("%q in the services view = %v, want %v", q, got, want)
		}
	}
}

// A host is a row when any asset on it matches, with the services that do. An
// address is a host too, and a name in two programs is two hosts.
func TestHostsViewFoldsServices(t *testing.T) {
	w := setup(t)
	w.add(t, svc{program: "acme", host: "10.0.0.5", port: 8443, status: 200, title: "Appliance", age: time.Hour})
	w.exec(t, `UPDATE asset SET kind = 'ip' WHERE key = '10.0.0.5'`)
	w.exec(t, `UPDATE asset_current SET kind = 'ip' WHERE key = '10.0.0.5'`)
	w.add(t, svc{program: "acme", host: "app.acme.com", port: 443, status: 200, title: "Home", age: time.Hour})
	w.add(t, svc{program: "foo", host: "app.acme.com", port: 9443, status: 200, title: "Home", age: time.Hour})
	for q, want := range map[string]map[string][]string{
		"title:Appliance":        {"Acme Corp 10.0.0.5": {"10.0.0.5:8443/tcp"}},
		"cname:*.cloudflare.net": {"Acme Corp www.acme.com": nil}, // it matches by itself
		"host:app.acme.com": {
			"Acme Corp app.acme.com": {"app.acme.com:443/tcp", "app.acme.com:8443/tcp"}, "Foo app.acme.com": {"app.acme.com:9443/tcp"},
		},
		"host:app.acme.com port:443,9443 program:acme": {"Acme Corp app.acme.com": {"app.acme.com:443/tcp"}},
	} {
		rows := w.search(t, search.Request{Query: q, View: search.ViewHosts, Limit: 50}).Rows
		if len(rows) != len(want) {
			t.Errorf("%s: %d hosts, want %d", q, len(rows), len(want))
		}
		for _, r := range rows {
			if services, ok := want[r.Program+" "+r.Key]; !ok || !slices.Equal(r.Services, services) {
				t.Errorf("%s: %s of %s with %v, want %v", q, r.Key, r.Program, r.Services, services)
			}
		}
	}
}

// Clicking a facet adds its term: it must select as many rows as the facet says,
// whatever the value holds. Neither folds, in the hosts view either.
func TestAFacetSelectsWhatItCounts(t *testing.T) {
	w := setup(t)
	w.program(t, `Bar "(Beta)", Inc.`, "bar")
	w.add(t, svc{
		program: "bar", host: "bar.test", port: 443, status: 999, cdn: "a b", state: "flapping", triage: "interesting", age: time.Hour,
		techs: map[string]string{"Vue@next, (beta)": "3", "1..2": "", "/x/": "", "<y": ""},
	})
	const query = "program:acme OR program:bar"
	for _, view := range []string{search.ViewServices, search.ViewHosts} {
		facets, err := search.Facets(context.Background(), w.st.Pool, search.Request{Query: query, View: view, Now: now})
		if err != nil {
			t.Fatal(err)
		}
		if len(facets) != 7 {
			t.Errorf("%s: %d facets", view, len(facets))
		}
		for name, counts := range facets {
			if len(counts) < 2 {
				t.Errorf("%s: facet %s has %d values, too few to tell them apart", view, name, len(counts))
			}
			for _, c := range counts {
				if got := len(w.export(t, search.Request{Query: "(" + query + ") " + c.Term, View: view}, true)); got != c.Count {
					t.Errorf("%s: %s %q counts %d, its term %s selects %d", view, name, c.Value, c.Count, c.Term, got)
				}
			}
		}
		// Ten services of acme and one of bar, and as many hosts. Each has a
		// program, a state and a triage, "new" when you said nothing.
		want := map[string]int{search.ViewServices: 11, search.ViewHosts: 22}[view]
		for _, name := range []string{"programs", "state", "triage"} {
			total := 0
			for _, c := range facets[name] {
				total += c.Count
			}
			if total != want {
				t.Errorf("%s: %d assets counted by %s, want %d", view, total, name, want)
			}
		}
	}
}

func TestFacetsKeepTheMostFrequent(t *testing.T) {
	w := empty(t)
	for i := range 25 {
		w.host(t, "acme", string(rune('a'+i)), map[string]any{"port": 1000 + i})
	}
	w.host(t, "acme", "twice", map[string]any{"port": 1024})
	facets, err := search.Facets(context.Background(), w.st.Pool, search.Request{View: search.ViewAssets, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	ports := facets["ports"]
	if len(ports) != 20 || ports[0].Value != "1024" || ports[0].Count != 2 {
		t.Errorf("%d ports, the first %+v: want 20, and 1024 first with 2", len(ports), ports)
	}
}

// An export holds the matching assets, newest first: in the hosts view too, the
// services themselves and not their host.
func TestAnExportIsNotFolded(t *testing.T) {
	w := setup(t)
	for _, view := range []string{search.ViewServices, search.ViewHosts} {
		var got []string
		for _, r := range w.export(t, search.Request{Query: "port:8080 program:acme", View: view}, true) {
			got = append(got, r.Key)
		}
		if want := []string{"dev1.acme.com:8080/tcp", "dev2.acme.com:8080/tcp", "jenkins.acme.com:8080/tcp"}; !slices.Equal(got, want) {
			t.Errorf("%s: exported %v, want %v", view, got, want)
		}
	}
}

// A client gone stops the read, instead of walking the inventory for no one.
func TestAnExportStopsWithItsReader(t *testing.T) {
	w := setup(t)
	gone := errors.New("gone")
	n := 0
	err := search.Export(context.Background(), w.st.Pool, search.Request{Now: now}, search.ExportOptions{Light: true}, func(search.Row) error { n++; return gone })
	if !errors.Is(err, gone) || n != 1 {
		t.Errorf("%v after %d rows", err, n)
	}
}

func TestLightExportSkipsWhatItDoesNotPrint(t *testing.T) {
	w := setup(t)
	req := search.Request{Query: "has:screenshot"}
	full, light := w.export(t, req, false), w.export(t, req, true)
	if len(full) != 1 || len(light) != 1 {
		t.Fatalf("%d and %d rows, want 1", len(full), len(light))
	}
	if !slices.Equal(full[0].Technologies, []string{"Nginx@1.24.0", "PHP@8.1.2"}) || full[0].Thumbnail == nil {
		t.Errorf("full: technologies %v, thumbnail %v", full[0].Technologies, full[0].Thumbnail)
	}
	if len(light[0].Technologies) != 0 || light[0].Thumbnail != nil || light[0].URL() != full[0].URL() {
		t.Errorf("light = %+v", light[0])
	}
}

// An alert tracks what its view shows: hosts in the hosts view, the matching
// assets elsewhere.
func TestMatchesAreWhatTheViewShows(t *testing.T) {
	w := setup(t)
	matches := func(q, view string) ([]uuid.UUID, error) {
		return search.Matches(context.Background(), w.st.Pool, search.Request{Query: q, View: view, Now: now})
	}
	for _, view := range []string{search.ViewServices, search.ViewHosts} {
		const q = "port:8080 program:acme"
		got, err := matches(q, view)
		if err != nil {
			t.Fatal(err)
		}
		var want []uuid.UUID
		for _, r := range w.search(t, search.Request{Query: q, View: view, Limit: 50}).Rows {
			want = append(want, r.AssetID)
		}
		slices.SortFunc(got, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
		slices.SortFunc(want, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
		if len(want) != 3 || !slices.Equal(got, want) {
			t.Errorf("%s: matches %v, want the rows %v", view, got, want)
		}
	}
	// As a parameter nil is NULL, which would keep the matches that are gone.
	if got, err := matches("port:1", search.ViewServices); err != nil || got == nil || len(got) != 0 {
		t.Errorf("matching nothing = %#v, %v, want an empty list", got, err)
	}
}
