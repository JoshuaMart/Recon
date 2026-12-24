//go:build integration

package search_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JoshuaMart/recon/internal/fingerprint"
	"github.com/JoshuaMart/recon/internal/search"
	"github.com/JoshuaMart/recon/internal/store"
	"github.com/JoshuaMart/recon/internal/store/storetest"
)

var now = time.Now().UTC().Truncate(time.Microsecond)

type svc struct {
	program  string
	host     string
	port     int
	status   int
	title    string
	server   string
	cdn      string
	favicon  string
	age      time.Duration
	state    string
	triage   string
	techs    map[string]string // name -> version
	category map[string]string
	headers  string
	shot     bool
	ips      string
	cname    string
}

// world is an inventory to search in.
type world struct {
	st       *store.Store
	programs map[string]uuid.UUID
}

func (w *world) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := w.st.Pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func (w *world) program(t *testing.T, name, slug string) {
	t.Helper()
	var id uuid.UUID
	if err := w.st.Pool.QueryRow(context.Background(),
		`INSERT INTO program (origin, platform, slug, name, created_at, updated_at) VALUES ('scopesextractor', 'hackerone', $1, $2, now(), now()) RETURNING id`,
		slug, name).Scan(&id); err != nil {
		t.Fatal(err)
	}
	w.programs[slug] = id
}

// host adds a bare host, with the given columns of asset_current set.
func (w *world) host(t *testing.T, program, name string, columns map[string]any) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := w.st.Pool.QueryRow(context.Background(), `
		WITH a AS (
		  INSERT INTO asset (program_id, kind, key, host, discovery_source, scope_status, first_seen, last_seen)
		  VALUES ($1, 'fqdn', $2, $2, 'fastrecon', 'in_scope', $3, $3) RETURNING id)
		INSERT INTO asset_current (asset_id, program_id, kind, key, host, scope_status, lifecycle, first_seen, last_seen, lifecycle_since)
		SELECT id, $1, 'fqdn', $2, $2, 'in_scope', 'active', $3, $3, $3 FROM a RETURNING asset_id`,
		w.programs[program], name, now).Scan(&id); err != nil {
		t.Fatal(err)
	}
	for column, v := range columns {
		w.exec(t, `UPDATE asset_current SET `+column+` = $2 WHERE asset_id = $1`, id, v)
	}
	return id
}

func (w *world) add(t *testing.T, s svc) {
	t.Helper()
	ctx := context.Background()
	pid := w.programs[s.program]
	key := fmt.Sprintf("%s:%d/tcp", s.host, s.port)
	if s.state == "" {
		s.state = "active"
	}
	first := now.Add(-s.age)
	var hostID, id uuid.UUID
	// The host, then the service on it.
	if err := w.st.Pool.QueryRow(ctx, `INSERT INTO asset (program_id, kind, key, host, discovery_source, scope_status, first_seen, last_seen)
		VALUES ($1, 'fqdn', $2, $2, 'fastrecon', 'in_scope', $3, $3)
		ON CONFLICT (program_id, kind, key) DO UPDATE SET last_seen = EXCLUDED.last_seen RETURNING id`, pid, s.host, first).Scan(&hostID); err != nil {
		t.Fatal(err)
	}
	if _, err := w.st.Pool.Exec(ctx, `INSERT INTO asset_current (asset_id, program_id, kind, key, host, scope_status, lifecycle, first_seen, last_seen, lifecycle_since, ips, cname)
		VALUES ($1, $2, 'fqdn', $3, $3, 'in_scope', 'active', $4, $4, $4, $5::inet[], $6::text[]) ON CONFLICT DO NOTHING`,
		hostID, pid, s.host, first, pgArray(s.ips), pgArray(s.cname)); err != nil {
		t.Fatal(err)
	}
	if err := w.st.Pool.QueryRow(ctx, `INSERT INTO asset (program_id, kind, key, host, port, scheme, parent_asset_id, discovery_source, scope_status, first_seen, last_seen)
		VALUES ($1, 'service', $2, $3, $4, 'https', $5, 'fastrecon', 'in_scope', $6, $6) RETURNING id`, pid, key, s.host, s.port, hostID, first).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := w.st.Pool.Exec(ctx, `INSERT INTO asset_current (asset_id, program_id, kind, key, host, port, scheme, scope_status, lifecycle,
		  http_state, status_code, title, server, cdn, favicon_hash, headers, first_seen, last_seen, lifecycle_since, ips)
		VALUES ($1, $2, 'service', $3, $4, $5, 'https', 'in_scope', $6, 'responding', $7, NULLIF($8, ''), NULLIF($9, ''), NULLIF($10, ''),
		  NULLIF($11, ''), NULLIF($12, '')::jsonb, $13, $13, $13, $14::inet[])`,
		id, pid, key, s.host, s.port, s.state, s.status, s.title, s.server, s.cdn, s.favicon, s.headers, first, pgArray(s.ips)); err != nil {
		t.Fatal(err)
	}
	for name, v := range s.techs {
		cat := s.category[name]
		if _, err := w.st.Pool.Exec(ctx, `INSERT INTO asset_tech (asset_id, name, category, version_raw, version) VALUES ($1, $2, $3, $4, $5::int[])`,
			id, name, cat, v, fingerprint.ParseVersion(v)); err != nil {
			t.Fatal(err)
		}
	}
	if s.triage != "" {
		if _, err := w.st.Pool.Exec(ctx, `INSERT INTO triage (asset_id, state) VALUES ($1, $2)`, id, s.triage); err != nil {
			t.Fatal(err)
		}
	}
	if s.shot {
		if _, err := w.st.Pool.Exec(ctx, `INSERT INTO screenshot (asset_id, key, thumb_key, phash, bytes, width, height, taken_at)
			VALUES ($1, $2, $3, 0, 1, 1, 1, now())`, id, id.String()+".jpg", id.String()+"t.jpg"); err != nil {
			t.Fatal(err)
		}
	}
}

func pgArray(csv string) *string {
	if csv == "" {
		return nil
	}
	s := "{" + csv + "}"
	return &s
}

// empty is two programs without assets.
func empty(t *testing.T) *world {
	t.Helper()
	w := &world{st: storetest.New(t), programs: map[string]uuid.UUID{}}
	w.program(t, "Acme Corp", "acme")
	w.program(t, "Foo", "foo")
	return w
}

// setup is the inventory the examples of the search page are run against.
func setup(t *testing.T) *world {
	t.Helper()
	w := empty(t)
	day := 24 * time.Hour
	for _, s := range []svc{
		{
			program: "acme", host: "app.acme.com", port: 8443, status: 200, title: "Admin Dashboard", server: "nginx/1.24.0",
			favicon: "-1293034", age: 2 * day, shot: true, techs: map[string]string{"Nginx": "1.24.0", "PHP": "8.1.2"},
			category: map[string]string{"Nginx": "Web servers"}, headers: `{"x-powered-by":"PHP/8.1.2"}`, ips: "10.1.2.3",
		},
		{
			program: "acme", host: "www.acme.com", port: 443, status: 200, title: "Sign in", cdn: "cloudflare", age: 3 * day,
			techs: map[string]string{"Nginx": "1.24.3", "WordPress": "6.1.2"}, cname: "acme.cdn.cloudflare.net",
		},
		{
			program: "acme", host: "dev1.acme.com", port: 8080, status: 403, title: "Forbidden", favicon: "-1293034", age: 5 * day,
			triage: "ignored", techs: map[string]string{"Nginx": ""},
		},
		{program: "acme", host: "dev2.acme.com", port: 8080, status: 401, title: "Login required", favicon: "-1293034", age: 6 * day},
		{program: "acme", host: "eviltarget.com", port: 443, status: 500, title: "Error", age: 10 * day},
		{
			program: "foo", host: "old.foo.io", port: 443, status: 401, favicon: "-1293034", age: 30 * day,
			techs: map[string]string{"WordPress": "4.9"},
		},
		{
			program: "acme", host: "jenkins.acme.com", port: 8080, status: 200, title: "Dashboard [Jenkins]", age: 8 * day,
			techs: map[string]string{"Jenkins": "2.401"},
		},
		{program: "acme", host: "docker.acme.com", port: 2375, status: 404, age: 1 * day, state: "candidate"},
		{program: "acme", host: "gone.acme.com", port: 6443, status: 0, age: 40 * day, state: "inactive"},
		{program: "acme", host: "es.acme.com", port: 9200, status: 200, age: 4 * day},
		{program: "acme", host: "kibana.acme.com", port: 5601, status: 302, age: 4 * day},
	} {
		w.add(t, s)
	}
	// The version table, one nginx per version on its own host.
	for _, v := range []string{"1.2", "1.9", "1.23.9", "1.24", "1.24.9", "1.25", "1.25.0", "1.25.1", "1.30", "2.0"} {
		w.add(t, svc{
			program: "foo", host: "nginx-" + strings.ReplaceAll(v, ".", "-") + ".v.test", port: 443, status: 200, age: 90 * day,
			techs: map[string]string{"Nginx": v},
		})
	}
	for _, v := range []string{"5.0", "6.1.5", "6.2"} {
		w.add(t, svc{
			program: "foo", host: "wp-" + strings.ReplaceAll(v, ".", "-") + ".v.test", port: 443, status: 200, age: 90 * day,
			techs: map[string]string{"WordPress": v},
		})
	}
	for _, v := range []string{"7.4", "8.0.1", "8.1"} {
		w.add(t, svc{
			program: "foo", host: "php-" + strings.ReplaceAll(v, ".", "-") + ".v.test", port: 443, status: 200, age: 90 * day,
			techs: map[string]string{"PHP": v},
		})
	}
	w.add(t, svc{program: "foo", host: "jq.v.test", port: 443, status: 200, age: 90 * day, techs: map[string]string{"jQuery": ""}})
	return w
}

// keys lists what a query selects, sorted.
func (w *world) keys(t *testing.T, q, view string) []string {
	t.Helper()
	var out []string
	req := search.Request{Query: q, View: view, Limit: 500, Now: now}
	for {
		page, err := search.Search(context.Background(), w.st.Pool, req)
		if err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		for _, r := range page.Rows {
			out = append(out, r.Key)
		}
		if page.Next == "" {
			break
		}
		req.Cursor = page.Next
	}
	slices.Sort(out)
	return out
}

// hosts is the host of each service key.
func hosts(keys []string) []string {
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		h, _, _ := strings.Cut(k, ":")
		out = append(out, h)
	}
	return out
}
