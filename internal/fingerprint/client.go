// Package fingerprint drives the Fingerprinter library and turns a render into
// what the inventory keeps: a normalized observation, technologies with parsed
// versions, and a screenshot.
package fingerprint

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/JoshuaMart/fingerprinter"
	"github.com/JoshuaMart/fingerprinter/model"
)

// pagesPerScan is how many browser pages the library counts for one scan: it
// runs a third of its page limit at once, and the others wait.
const pagesPerScan = 3

// Client renders pages in the browsers it is given. It connects on the first
// Health that finds them all up, so Recon starts without them.
type Client struct {
	Browsers    []string // the CDP address of each Chrome, http://host:port
	Concurrency int      // the most Scan calls at once: none then waits for another
	Timeout     time.Duration
	PageTimeout time.Duration // within Timeout, the loading of one page
	UserAgent   string
	Log         *slog.Logger

	mu      sync.Mutex
	fp      *fingerprinter.Fingerprinter // nil until connected
	version string
}

// Health returns the library's version, or an error when a browser does not
// answer. Scans are spread over all of them, so one down is enough.
func (c *Client) Health(ctx context.Context) (string, error) {
	for _, b := range c.Browsers {
		if err := alive(ctx, b); err != nil {
			return "", fmt.Errorf("browser %s: %w", b, err)
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.fp == nil {
		if err := c.connect(ctx); err != nil {
			return "", err
		}
	}
	return c.version, nil
}

// alive asks a Chrome for its version. It refuses a Host that is neither
// localhost nor an address.
func alive(ctx context.Context, browser string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(browser, "/")+"/json/version", nil)
	if err != nil {
		return err
	}
	req.Host = "localhost"
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return errors.New(res.Status)
	}
	return nil
}

func (c *Client) connect(ctx context.Context) error {
	fp, err := fingerprinter.New(
		fingerprinter.WithRemoteBrowser(c.Browsers...),
		fingerprinter.WithMaxPages(c.Concurrency*pagesPerScan),
		fingerprinter.WithScanTimeout(c.Timeout),
		fingerprinter.WithPageTimeout(c.PageTimeout),
		fingerprinter.WithHeaders(map[string]string{"User-Agent": c.UserAgent}),
		fingerprinter.WithHTTPClient(probeClient(c.UserAgent, attached)),
		fingerprinter.WithLogger(c.Log),
	)
	if err != nil {
		return err
	}
	// The version is only given with a result, and this one sends nothing.
	r, err := fp.Analyze(ctx, model.Response{URL: "http://localhost/"})
	if err != nil {
		fp.Close()
		return err
	}
	c.fp, c.version = fp, r.Version
	return nil
}

// Close disconnects from the browsers. A scan still running fails.
func (c *Client) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.fp != nil {
		c.fp.Close()
		c.fp = nil
	}
}

// Scan renders one URL, with a screenshot.
func (c *Client) Scan(ctx context.Context, url string) (r *model.Result, err error) {
	c.mu.Lock()
	fp := c.fp
	c.mu.Unlock()
	if fp == nil {
		return nil, errors.New("fingerprinter: not connected to the browsers")
	}
	// The page is parsed in this process: one that breaks a parser fails its
	// render, not Recon. The detections run in goroutines this does not cover.
	defer func() {
		if p := recover(); p != nil {
			r, err = nil, fmt.Errorf("fingerprinter: panic: %v", p)
		}
	}()
	res, err := fp.Scan(ctx, url, fingerprinter.ScanScreenshot())
	if err != nil {
		if reason, ok := navError(err, url); ok {
			return nil, &UnreachableError{Reason: reason}
		}
		return nil, fmt.Errorf("fingerprinter: %w", err)
	}
	return storable(res)
}

// ErrUnreachable is the target not answering the browser: a measurement. Any
// other error of a scan is the renderer's.
var ErrUnreachable = errors.New("target did not answer the browser")

// UnreachableError is a target the browser could not render, with why: a
// network error code in lower case (connection_refused), timeout, or
// no_response.
type UnreachableError struct{ Reason string }

func (e *UnreachableError) Error() string { return "target did not answer the browser: " + e.Reason }
func (e *UnreachableError) Unwrap() error { return ErrUnreachable }

// Reason is why a target could not be rendered, no_response when the error
// does not say.
func Reason(err error) string {
	if u, ok := errors.AsType[*UnreachableError](err); ok {
		return u.Reason
	}
	return "no_response"
}

// navError reads a scan error about the target: the browser got no response, or
// its navigation failed (net::ERR_*, or a page that never loaded). The library
// has no type for it, so it is told by its text, from the start: a browser lost
// on the way quotes the navigation it was in.
func navError(err error, url string) (string, bool) {
	text := strings.TrimPrefix(err.Error(), "scan: ")
	if text == "no responses received" {
		return "no_response", true
	}
	cause, ok := strings.CutPrefix(text, "navigating to "+url+": ")
	if !ok {
		return "", false
	}
	if code, ok := strings.CutPrefix(cause, "navigation failed: net::ERR_"); ok {
		return strings.ToLower(code), true
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout", true
	}
	return "navigation_failed", true
}

// storable makes a result one PostgreSQL takes: a page puts what it wants in
// its title, and a NUL or a broken UTF-8 sequence could never be written. It
// goes through JSON, which mends the sequences and leaves the page's body out.
func storable(r *model.Result) (*model.Result, error) {
	raw, err := json.Marshal(r)
	if err != nil {
		return nil, fmt.Errorf("fingerprinter: encode: %w", err)
	}
	var out model.Result
	if err := json.Unmarshal(dropNUL(raw), &out); err != nil {
		return nil, fmt.Errorf("fingerprinter: decode: %w", err)
	}
	return &out, nil
}

// dropNUL removes the NULs a JSON text escapes. A page can put one in its title,
// and PostgreSQL stores none: its render could never be written.
func dropNUL(raw []byte) []byte {
	const nul = `\u0000`
	if !bytes.Contains(raw, []byte(nul)) {
		return raw
	}
	out := make([]byte, 0, len(raw))
	for len(raw) > 0 {
		n := 1
		switch {
		case bytes.HasPrefix(raw, []byte(nul)):
			raw = raw[len(nul):]
			continue
		case raw[0] == '\\' && len(raw) > 1:
			n = 2 // an escape is one thing: the second backslash of \\ starts none
		}
		out = append(out, raw[:n]...)
		raw = raw[n:]
	}
	return out
}

// Major is a semantic version's major component, "v1.2.3" giving 1. ok is
// false for anything else, a commit hash or "main": such a version says
// nothing about what changed, so it cannot justify rendering everything again.
func Major(v string) (major int, ok bool) {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	head, rest, dotted := strings.Cut(v, ".")
	if !dotted || rest == "" {
		return 0, false
	}
	n, err := strconv.Atoi(head)
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}
