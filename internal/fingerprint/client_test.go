package fingerprint

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// The answers below are the Fingerprinter's own, as logged in production.
func TestScanTellsTheTargetFromTheRenderer(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
		reason string // empty: the renderer's fault
	}{
		{500, `{"error":"scan failed: scan: navigating to https://auth.example.fr/: navigation failed: net::ERR_CERT_COMMON_NAME_INVALID"}`, "cert_common_name_invalid"},
		{500, `{"error":"scan failed: scan: navigating to http://ywh.example.fr/: navigation failed: net::ERR_CONNECTION_REFUSED"}`, "connection_refused"},
		{500, `{"error":"scan failed: scan: navigating to http://ywh.example.fr/: context deadline exceeded"}`, "timeout"},
		{500, `{"error":"scan failed: no responses received"}`, "no_response"},
		{408, `{"error":"scan timed out"}`, "timeout"},
		{500, `{"error":"scan failed: scan: navigating to http://ywh.example.fr/: navigation failed"}`, "navigation_failed"},
		{500, `{"error":"browser pool exhausted"}`, ""},
		{502, `bad gateway`, ""},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(tc.status)
			_, _ = w.Write([]byte(tc.body))
		}))
		_, err := NewClient(srv.URL, time.Second).Scan(context.Background(), "https://x.example/")
		srv.Close()
		if got := errors.Is(err, ErrUnreachable); got != (tc.reason != "") {
			t.Errorf("%d %s: unreachable = %v (%v), want %v", tc.status, tc.body, got, err, tc.reason != "")
			continue
		}
		if tc.reason != "" && Reason(err) != tc.reason {
			t.Errorf("%s: reason %q, want %q", tc.body, Reason(err), tc.reason)
		}
	}
}

// The renderer is asked for a screenshot, which is off by default, and its answer
// read as it is.
func TestScanAsksForAScreenshot(t *testing.T) {
	var asked string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		asked = r.Method + " " + r.URL.Path + " " + string(body)
		_, _ = w.Write([]byte(`{"version":"v1.4.0","screenshot":"AAAA","external_redirect":"https://sso.example/"}`))
	}))
	defer srv.Close()
	r, err := NewClient(srv.URL+"/", time.Second).Scan(context.Background(), "https://x.example/")
	if err != nil {
		t.Fatal(err)
	}
	if want := `POST /scan {"options":{"screenshot":true},"url":"https://x.example/"}`; asked != want {
		t.Errorf("asked %s, want %s", asked, want)
	}
	if r.Version != "v1.4.0" || r.Screenshot == nil || *r.Screenshot != "AAAA" || r.ExternalRedirect != "https://sso.example/" {
		t.Errorf("result = %+v", r)
	}
}

// A saturated renderer says when to come back. One that does not say is not
// asked again at once.
func TestScanReadsHowLongToWait(t *testing.T) {
	for header, want := range map[string]time.Duration{"7": 7 * time.Second, "": time.Second, "0": time.Second, "soon": time.Second} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Retry-After", header)
			w.WriteHeader(http.StatusTooManyRequests)
		}))
		_, err := NewClient(srv.URL, time.Second).Scan(context.Background(), "https://x.example/")
		srv.Close()
		if busy, ok := errors.AsType[*BusyError](err); !ok || busy.RetryAfter != want {
			t.Errorf("Retry-After %q: %v, want busy for %s", header, err, want)
		}
	}
}

func TestHealthGivesTheVersionOrAnError(t *testing.T) {
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" {
			status = http.StatusNotFound
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"status":"ok","version":"v1.4.0"}`))
	}))
	defer srv.Close()
	c := NewClient(srv.URL, time.Second)
	if v, err := c.Health(context.Background()); err != nil || v != "v1.4.0" {
		t.Errorf("health = %q, %v", v, err)
	}
	status = http.StatusServiceUnavailable
	if v, err := c.Health(context.Background()); err == nil {
		t.Errorf("a 503 reads as healthy, version %q", v)
	}
}

// A page can put a NUL in its title, which PostgreSQL does not store: the
// result could never be written, and the target was rendered again without end.
func TestScanDropsNUL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"chain":[{"url":"https://x.example/","status_code":200,"title":"a\u0000\u0000b\\u0000c"}],
			"technologies":[{"name":"PHP","proof":{"body":"\u0000<?php"}}]}`))
	}))
	defer srv.Close()
	r, err := NewClient(srv.URL, time.Second).Scan(context.Background(), "https://x.example/")
	if err != nil {
		t.Fatal(err)
	}
	// An escaped backslash before u0000 is text, not a NUL.
	if got := *r.Chain[0].Title; got != `ab\u0000c` {
		t.Errorf("title = %q", got)
	}
	if got := string(r.Technologies[0].Proof); got != `{"body":"<?php"}` {
		t.Errorf("proof = %s", got)
	}
}
