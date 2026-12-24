package ui

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

const page = `<!doctype html><html><head><script type="module" src="/_app/x.js"></script></head>` +
	`<body><script>boot()</script></body></html>`

func get(t *testing.T, h http.Handler, method, p string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), method, p, nil))
	return rec
}

func build() http.Handler {
	return Handler(fstest.MapFS{
		"index.html":              {Data: []byte(page)},
		"_app/immutable/entry.js": {Data: []byte("1")},
		"favicon.svg":             {Data: []byte("<svg/>")},
	})
}

// The interface routes its own paths, on the last page built.
func TestAPathThatNamesNoFileIsThePage(t *testing.T) {
	for _, p := range []string{"/", "/index.html", "/assets/0193", "/wildcards", "/_app"} {
		rec := get(t, build(), "GET", p)
		if rec.Code != 200 || rec.Body.String() != page || rec.Header().Get("Cache-Control") != "no-cache" || rec.Header().Get("Content-Type") != "text/html; charset=utf-8" {
			t.Errorf("%s = %d %q, want the page, never cached", p, rec.Code, rec.Header())
		}
	}
	if rec := get(t, build(), "POST", "/"); rec.Code != 405 {
		t.Errorf("POST = %d, want 405", rec.Code)
	}
}

func TestFilesOfTheBuild(t *testing.T) {
	for p, want := range map[string]struct {
		code         int
		body, cached string
	}{
		"/_app/immutable/entry.js": {200, "1", "public, max-age=31536000, immutable"},
		"/favicon.svg":             {200, "<svg/>", ""}, // its name does not change with its content
		// A stale chunk must fail loudly, not load the page as a script.
		"/_app/immutable/gone.js": {404, "404 page not found\n", ""},
	} {
		rec := get(t, build(), "GET", p)
		if rec.Code != want.code || rec.Body.String() != want.body || rec.Header().Get("Cache-Control") != want.cached {
			t.Errorf("%s = %d %q, cached %q", p, rec.Code, rec.Body, rec.Header().Get("Cache-Control"))
		}
	}
}

// Titles and screenshots written by targets are shown here: only the scripts of
// the build run, and the inline one by its hash.
func TestThePolicyAllowsOnlyTheBootScript(t *testing.T) {
	h := get(t, build(), "GET", "/").Header()
	policy := map[string]string{}
	for d := range strings.SplitSeq(h.Get("Content-Security-Policy"), "; ") {
		name, sources, _ := strings.Cut(d, " ")
		policy[name] = sources
	}
	sum := sha256.Sum256([]byte("boot()"))
	for name, want := range map[string]string{
		"script-src":      "'self' 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'",
		"default-src":     "'self'",
		"connect-src":     "'self'",
		"object-src":      "'none'",
		"base-uri":        "'none'",
		"frame-ancestors": "'none'",
	} {
		if policy[name] != want {
			t.Errorf("%s = %q, want %q", name, policy[name], want)
		}
	}
	if h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Referrer-Policy") != "no-referrer" {
		t.Errorf("headers = %v", h)
	}
}

func TestNoBuild(t *testing.T) {
	if rec := get(t, Handler(fstest.MapFS{}), "GET", "/"); rec.Code != 503 || !strings.Contains(rec.Body.String(), "make ui") {
		t.Errorf("no build = %d %q", rec.Code, rec.Body.String())
	}
}
