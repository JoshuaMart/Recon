//go:build integration

package api

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/JoshuaMart/recon/internal/store"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
	"github.com/JoshuaMart/recon/internal/store/storetest"
)

// client calls the API of a database of its own, with the key.
type client struct {
	t   *testing.T
	srv *httptest.Server
	st  *store.Store
}

func newClient(t *testing.T) *client { return newClientWith(t, nil) }

func newClientWith(t *testing.T, opt func(*Deps)) *client {
	t.Helper()
	return serveStore(t, storetest.New(t), opt)
}

// serveStore serves the API on st, configured with nothing opt does not set.
func serveStore(t *testing.T, st *store.Store, opt func(*Deps)) *client {
	t.Helper()
	d := Deps{
		Log: slog.New(slog.DiscardHandler), DB: st, Store: st, Auth: newTestAuth(t), DefaultAutoScan: "off",
	}
	if opt != nil {
		opt(&d)
	}
	srv := httptest.NewServer(Handler(d))
	t.Cleanup(srv.Close)
	return &client{t, srv, st}
}

type answer struct {
	code   int
	header http.Header
	body   string
}

func (c *client) send(method, path, body string) answer {
	c.t.Helper()
	req, err := http.NewRequestWithContext(c.t.Context(), method, c.srv.URL+path, strings.NewReader(body))
	if err != nil {
		c.t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+testKey)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		c.t.Fatal(err)
	}
	return answer{res.StatusCode, res.Header, string(b)}
}

// do is send for an answer in JSON.
func (c *client) do(method, path, body string) (int, map[string]any) {
	c.t.Helper()
	a := c.send(method, path, body)
	var out map[string]any
	if a.body != "" {
		if err := json.Unmarshal([]byte(a.body), &out); err != nil {
			c.t.Fatalf("%s %s = %d %q: %v", method, path, a.code, a.body, err)
		}
	}
	return a.code, out
}

// ok is do for a request that must succeed.
func (c *client) ok(method, path, body string) map[string]any {
	c.t.Helper()
	code, out := c.do(method, path, body)
	if code < 200 || code > 299 {
		c.t.Fatalf("%s %s = %d %v", method, path, code, out)
	}
	return out
}

func (c *client) get(path string) map[string]any {
	c.t.Helper()
	return c.ok("GET", path, "")
}

// refused checks that a request is refused, and with which error.
func (c *client) refused(method, path, body string, code int, kind string) {
	c.t.Helper()
	if got, out := c.do(method, path, body); got != code || out["error"] != kind {
		c.t.Errorf("%s %s %.100s = %d %v, want %d %s", method, path, body, got, out, code, kind)
	}
}

func (c *client) exec(sql string, args ...any) {
	c.t.Helper()
	if _, err := c.st.Pool.Exec(c.t.Context(), sql, args...); err != nil {
		c.t.Fatalf("%s: %v", sql, err)
	}
}

// program creates a manual program with acme.com in scope, declares entries in
// it, and returns its id.
func (c *client) program(name string, entries ...string) string {
	c.t.Helper()
	id := c.ok("POST", "/api/programs", fmt.Sprintf(`{"name":%q}`, name))["id"].(string)
	c.rule(id, "include", "apex", "acme.com")
	if len(entries) > 0 {
		b, err := json.Marshal(map[string]any{"entries": entries})
		if err != nil {
			c.t.Fatal(err)
		}
		c.ok("POST", "/api/programs/"+id+"/assets", string(b))
	}
	return id
}

// rule opens a rule and returns its id.
func (c *client) rule(program, kind, matcher, pattern string) string {
	c.t.Helper()
	return c.ok("POST", "/api/programs/"+program+"/rules",
		fmt.Sprintf(`{"kind":%q,"matcher":%q,"pattern":%q}`, kind, matcher, pattern))["id"].(string)
}

func (c *client) asset(program, kind, key string) string {
	c.t.Helper()
	a, err := c.st.Q.GetAssetByKey(c.t.Context(), sqlcgen.GetAssetByKeyParams{ProgramID: uuid.MustParse(program), Kind: kind, Key: key})
	if err != nil {
		c.t.Fatalf("%s %s: %v", kind, key, err)
	}
	return a.ID.String()
}

func (c *client) current(asset string) sqlcgen.AssetCurrent {
	c.t.Helper()
	cur, err := c.st.Q.GetAssetCurrent(c.t.Context(), uuid.MustParse(asset))
	if err != nil {
		c.t.Fatal(err)
	}
	return cur
}

// rows is a list of an answer.
func rows(t *testing.T, body map[string]any, name string) []map[string]any {
	t.Helper()
	l, ok := body[name].([]any)
	if !ok {
		t.Fatalf("%s = %v, want a list", name, body[name])
	}
	out := make([]map[string]any, 0, len(l))
	for _, v := range l {
		out = append(out, v.(map[string]any))
	}
	return out
}
