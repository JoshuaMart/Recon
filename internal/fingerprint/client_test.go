package fingerprint

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/JoshuaMart/fingerprinter/model"
)

// The errors below are the library's own, as it wraps them.
func TestAScanErrorTellsTheTargetFromTheRenderer(t *testing.T) {
	const url = "https://x.example/"
	failed := errors.New
	navigating := func(cause error) error { return fmt.Errorf("navigating to %s: %w", url, cause) }
	for _, tc := range []struct {
		err    error
		reason string // empty: the renderer's fault
	}{
		{navigating(failed("navigation failed: net::ERR_CERT_COMMON_NAME_INVALID")), "cert_common_name_invalid"},
		{navigating(failed("navigation failed: net::ERR_CONNECTION_REFUSED")), "connection_refused"},
		{navigating(failed("navigation failed: net::ERR_HTTP2_PROTOCOL_ERROR")), "http2_protocol_error"},
		{navigating(failed("navigation failed: something new")), "navigation_failed"},
		{navigating(context.DeadlineExceeded), "timeout"},
		{failed("no responses received"), "no_response"},

		// A browser lost while it opens the page says nothing about the page.
		{fmt.Errorf("all reconnect retries exhausted for http://chrome-1:9222: %w", navigating(failed("lost the connection"))), ""},
		{failed("browser backend http://chrome-1:9222 unreachable: connection refused"), ""},
		{fmt.Errorf("getting page: creating page: %w", context.DeadlineExceeded), ""},
		{context.DeadlineExceeded, ""},
	} {
		err := fmt.Errorf("scan: %w", tc.err)
		if reason, ok := navError(err, url); reason != tc.reason || ok != (tc.reason != "") {
			t.Errorf("%v: %q, %v, want %q", err, reason, ok, tc.reason)
		}
	}
}

// A page puts what it wants in its title, and PostgreSQL takes neither a NUL nor
// a broken sequence: the result could never be written, and the target was
// rendered again without end.
func TestStorableMendsWhatThePageWrote(t *testing.T) {
	title := "a\x00\x00b\\u0000c caf\xe9"
	r, err := storable(&model.Result{
		Chain:        []model.Hop{{URL: "https://x.example/", Title: &title, Body: []byte("<html>")}},
		Technologies: []model.Technology{{Name: "PHP", Version: "8\xff", Proof: &model.Proof{Body: []string{"\x00<?php"}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	// An escaped backslash before u0000 is text, not a NUL.
	if got := *r.Chain[0].Title; got != "ab\\u0000c caf\ufffd" {
		t.Errorf("title = %q", got)
	}
	if got := r.Technologies[0]; got.Version != "8\ufffd" || got.Proof.Body[0] != "<?php" {
		t.Errorf("technology = %+v, proof %q", got, got.Proof.Body)
	}
	if r.Chain[0].Body != nil {
		t.Error("the page's body is kept in memory with its result")
	}
}

// One browser down stops the renders: they are spread over all of them.
func TestHealthNamesTheBrowserThatDoesNotAnswer(t *testing.T) {
	asked := ""
	up := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { asked = r.Host + r.URL.Path }))
	defer up.Close()
	down := httptest.NewServer(http.NotFoundHandler())
	defer down.Close()
	c := &Client{Browsers: []string{up.URL, down.URL}}
	if _, err := c.Health(t.Context()); err == nil || !strings.Contains(err.Error(), down.URL) || strings.Contains(err.Error(), up.URL) {
		t.Errorf("health = %v, want %s named", err, down.URL)
	}
	// Chrome refuses the name of a container as the Host.
	if asked != "localhost/json/version" {
		t.Errorf("asked %s", asked)
	}
	if _, err := c.Scan(t.Context(), "https://x.example/"); err == nil || errors.Is(err, ErrUnreachable) {
		t.Errorf("a scan before any connection = %v, want a fault of the renderer", err)
	}
}
