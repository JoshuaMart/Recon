package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const testKey = "0123456789abcdef0123456789abcdef"

func newTestAuth(t *testing.T) *Auth {
	t.Helper()
	a, err := NewAuth(testKey, "https://recon.example")
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func protected(a *Auth) http.Handler {
	return a.Require(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) }))
}

func login(t *testing.T, a *Auth, key string) *http.Cookie {
	t.Helper()
	rec := httptest.NewRecorder()
	a.Login(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/session", strings.NewReader(`{"key":"`+key+`"}`)))
	for _, c := range rec.Result().Cookies() {
		if c.Name == SessionCookie {
			return c
		}
	}
	return nil
}

func call(t *testing.T, h http.Handler, method string, mutate func(*http.Request)) int {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), method, "/api/programs", nil)
	if mutate != nil {
		mutate(r)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec.Code
}

func TestBearer(t *testing.T) {
	h := protected(newTestAuth(t))
	if got := call(t, h, http.MethodPost, func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+testKey) }); got != http.StatusTeapot {
		t.Errorf("good key = %d", got)
	}
	for name, header := range map[string]string{"wrong key": "Bearer nope", "not bearer": "Basic " + testKey} {
		if got := call(t, h, http.MethodGet, func(r *http.Request) { r.Header.Set("Authorization", header) }); got != http.StatusUnauthorized {
			t.Errorf("%s = %d, want 401", name, got)
		}
	}
	if got := call(t, h, http.MethodGet, nil); got != http.StatusUnauthorized {
		t.Errorf("no credential = %d, want 401", got)
	}
}

// session is a login and what sends its cookie, from an origin or none.
func session(t *testing.T, a *Auth) func(origin string) func(*http.Request) {
	t.Helper()
	c := login(t, a, testKey)
	if c == nil {
		t.Fatal("no cookie for the right key")
	}
	return func(origin string) func(*http.Request) {
		return func(r *http.Request) {
			r.AddCookie(c)
			if origin != "" {
				r.Header.Set("Origin", origin)
			}
		}
	}
}

func TestLoginGivesACookieForTheRightKey(t *testing.T) {
	a := newTestAuth(t)
	if login(t, a, "wrong") != nil {
		t.Error("a wrong key got a cookie")
	}
	if c := login(t, a, testKey); c == nil || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode || c.Path != "/" {
		t.Errorf("cookie = %+v", c)
	}
	// A browser drops a Secure cookie on a local http instance.
	local, err := NewAuth(testKey, "http://localhost:8080")
	if err != nil {
		t.Fatal(err)
	}
	if c := login(t, local, testKey); c == nil || c.Secure {
		t.Errorf("cookie over http = %+v, want it without Secure", c)
	}
}

func TestLogoutClearsTheCookie(t *testing.T) {
	rec := httptest.NewRecorder()
	newTestAuth(t).Logout(rec, httptest.NewRequestWithContext(t.Context(), http.MethodDelete, "/api/session", nil))
	// Another name or path would leave the session in the browser.
	if c := rec.Result().Cookies(); len(c) != 1 || c[0].Name != SessionCookie || c[0].Path != "/" || c[0].Value != "" || c[0].MaxAge != -1 {
		t.Errorf("cookies = %v, want the session's removed", c)
	}
}

func TestAWriteWithTheCookieNeedsOurOrigin(t *testing.T) {
	a := newTestAuth(t)
	h, from := protected(a), session(t, a)
	for _, tc := range []struct {
		method, origin string
		want           int
	}{
		{http.MethodGet, "", http.StatusTeapot},
		{http.MethodPost, "https://recon.example", http.StatusTeapot},
		{http.MethodPost, "https://evil.example", http.StatusForbidden},
		{http.MethodPost, "", http.StatusForbidden},
		{http.MethodPatch, "null", http.StatusForbidden},
		{http.MethodDelete, "http://recon.example", http.StatusForbidden},
	} {
		if got := call(t, h, tc.method, from(tc.origin)); got != tc.want {
			t.Errorf("%s from %q = %d, want %d", tc.method, tc.origin, got, tc.want)
		}
	}
}

func TestAWrongKeyIsRefusedEvenWithASession(t *testing.T) {
	a := newTestAuth(t)
	from := session(t, a)
	if got := call(t, protected(a), http.MethodGet, func(r *http.Request) {
		from("")(r)
		r.Header.Set("Authorization", "Bearer nope")
	}); got != http.StatusUnauthorized {
		t.Errorf("a wrong key beside a session = %d, want 401", got)
	}
}

func TestASessionEndsAndCannotBeExtended(t *testing.T) {
	a := newTestAuth(t)
	h, from := protected(a), session(t, a)
	c := login(t, a, testKey)
	c.Value = strings.Replace(c.Value, ".", "9.", 1)
	if got := call(t, h, http.MethodGet, func(r *http.Request) { r.AddCookie(c) }); got != http.StatusUnauthorized {
		t.Errorf("tampered expiry = %d, want 401", got)
	}
	start := time.Now()
	a.now = func() time.Time { return start.Add(sessionTTL - time.Hour) }
	if got := call(t, h, http.MethodGet, from("")); got != http.StatusTeapot {
		t.Errorf("an hour before its end = %d", got)
	}
	a.now = func() time.Time { return start.Add(sessionTTL + time.Hour) }
	if got := call(t, h, http.MethodGet, from("")); got != http.StatusUnauthorized {
		t.Errorf("expired session = %d, want 401", got)
	}
}

func TestChangingTheKeyEndsSessions(t *testing.T) {
	c := login(t, newTestAuth(t), testKey)
	other, err := NewAuth(strings.Repeat("x", 32), "https://recon.example")
	if err != nil {
		t.Fatal(err)
	}
	if got := call(t, protected(other), http.MethodGet, func(r *http.Request) { r.AddCookie(c) }); got != http.StatusUnauthorized {
		t.Errorf("old session under a new key = %d, want 401", got)
	}
}

// public_url may be written in any case or with its default port: the browser
// never sends it that way.
func TestOriginIsTheBrowsers(t *testing.T) {
	for publicURL, want := range map[string]string{
		"https://Recon.Example.com":       "https://recon.example.com",
		"https://recon.example.com:443/":  "https://recon.example.com",
		"http://localhost:80":             "http://localhost",
		"http://localhost:8080":           "http://localhost:8080",
		"https://recon.example.com:80":    "https://recon.example.com:80",
		"https://recon.example.com/recon": "https://recon.example.com",
	} {
		a, err := NewAuth(testKey, publicURL)
		if err != nil {
			t.Fatal(err)
		}
		if a.origin != want {
			t.Errorf("%s: origin %s, want %s", publicURL, a.origin, want)
		}
	}
}
