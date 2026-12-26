//go:build integration

package search_test

import (
	"context"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/JoshuaMart/recon/internal/search"
)

// urls are the addresses an export gives, sorted.
func (w *world) urls(t *testing.T, q string, noTwins bool) []string {
	t.Helper()
	var out []string
	err := search.Export(context.Background(), w.st.Pool, search.Request{Query: q, Now: now}, search.ExportOptions{Light: true, NoTwins: noTwins},
		func(r search.Row) error { out = append(out, r.URL()); return nil })
	if err != nil {
		t.Fatalf("%q: %v", q, err)
	}
	slices.Sort(out)
	return out
}

// web adds a service of acme on 80 or 443, with the scheme of its port.
func (w *world) web(t *testing.T, s svc, finalURL string) uuid.UUID {
	t.Helper()
	s.program = "acme"
	w.add(t, s)
	scheme := map[int]string{80: "http"}[s.port]
	if scheme == "" {
		scheme = "https"
	}
	var id uuid.UUID
	if err := w.st.Pool.QueryRow(context.Background(),
		`UPDATE asset_current SET scheme = $3, final_url = NULLIF($4, '') WHERE host = $1 AND port = $2 RETURNING asset_id`,
		s.host, s.port, scheme, finalURL).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// Only an address that HTTPS replaces is left out: what answers differently, and
// what has no HTTPS among the results, is kept.
func TestAnExportSkipsHTTPThatHTTPSReplaces(t *testing.T) {
	w := empty(t)
	for _, s := range []struct {
		svc
		finalURL string
	}{
		{svc{host: "moved.acme.com", port: 80, status: 301, title: "Moved"}, "https://moved.acme.com/"},
		{svc{host: "moved.acme.com", port: 443, status: 200, title: "Home"}, ""},
		{svc{host: "port.acme.com", port: 80, status: 301}, "https://port.acme.com:80/"},
		{svc{host: "port.acme.com", port: 443, status: 200}, ""},
		{svc{host: "same.acme.com", port: 80, status: 403}, ""},
		{svc{host: "same.acme.com", port: 443, status: 403}, ""},
		{svc{host: "title.acme.com", port: 80, status: 200, title: "Old app"}, ""},
		{svc{host: "title.acme.com", port: 443, status: 200, title: "Home"}, ""},
		{svc{host: "status.acme.com", port: 80, status: 200}, ""},
		{svc{host: "status.acme.com", port: 443, status: 403}, ""},
		{svc{host: "away.acme.com", port: 80, status: 301, title: "Moved"}, "https://away.acme.com.other.io/"},
		{svc{host: "away.acme.com", port: 443, status: 200, title: "Home"}, ""},
		{svc{host: "alone.acme.com", port: 80, status: 200}, ""},
		{svc{host: "dead.acme.com", port: 80, status: 200}, ""},
		{svc{host: "dead.acme.com", port: 443, status: 200, state: "archived"}, ""},
		{svc{host: "alt.acme.com", port: 443, status: 200}, ""},
	} {
		w.web(t, s.svc, s.finalURL)
	}
	alt := w.web(t, svc{host: "alt.acme.com", port: 8080, status: 200}, "")
	w.exec(t, `UPDATE asset_current SET scheme = 'http' WHERE asset_id = $1`, alt)

	all := w.urls(t, "", false)
	left := w.urls(t, "", true)
	var gone []string
	for _, u := range all {
		if !slices.Contains(left, u) {
			gone = append(gone, u)
		}
	}
	if want := []string{"http://moved.acme.com/", "http://port.acme.com/", "http://same.acme.com/"}; len(all) != 17 || !slices.Equal(gone, want) {
		t.Errorf("of %d addresses, left out %v, want %v", len(all), gone, want)
	}
	// Asked for alone, HTTP has nothing to replace it.
	for _, q := range []string{"port:80", "scheme:http host:same.acme.com", "port:80 OR host:nothing"} {
		if got, want := w.urls(t, q, true), w.urls(t, q, false); !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", q, got, want)
		}
	}
}

// A declared address is one of its own: its path counts.
func TestAnExportSkipsDeclaredHTTPThatHTTPSReplaces(t *testing.T) {
	w := empty(t)
	for _, u := range []string{"http://a.acme.com/x", "https://a.acme.com/x", "http://a.acme.com/y"} {
		id := w.host(t, "acme", "a"+u[len(u)-1:]+uuid.NewString()+".acme.com", nil)
		w.exec(t, `UPDATE asset_current SET kind = 'url', key = $2, host = 'a.acme.com', scheme = split_part($2, ':', 1) WHERE asset_id = $1`, id, u)
		w.exec(t, `UPDATE asset SET kind = 'url', key = $2, host = 'a.acme.com' WHERE id = $1`, id, u)
	}
	want := []string{"http://a.acme.com/y", "https://a.acme.com/x"}
	if got := w.urls(t, "", true); !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}
