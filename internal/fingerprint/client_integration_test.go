//go:build integration

package fingerprint

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

// chrome is a browser as the stacks run it, reached through a relay as in them:
// its address outlives the container behind it.
type chrome struct {
	testcontainers.Container
	url string
}

func startChrome(t *testing.T) *chrome {
	t.Helper()
	c, err := testcontainers.Run(t.Context(), "chromedp/headless-shell:latest",
		testcontainers.WithExposedPorts("9222/tcp"),
		testcontainers.WithCmd("--remote-allow-origins=*", "--ignore-certificate-errors", "--disable-dev-shm-usage", "--disable-gpu"),
		testcontainers.WithHostConfigModifier(func(h *container.HostConfig) {
			h.ExtraHosts = []string{"host.docker.internal:host-gateway"}
		}),
		testcontainers.WithWaitStrategy(wait.ForHTTP("/json/version").WithPort("9222/tcp")),
	)
	testcontainers.CleanupContainer(t, c)
	if err != nil {
		t.Fatal(err)
	}
	l := listen(t, "127.0.0.1:0")
	go func() {
		for {
			from, err := l.Accept()
			if err != nil {
				return
			}
			go relay(from, c)
		}
	}()
	return &chrome{Container: c, url: "http://" + l.Addr().String()}
}

func listen(t *testing.T, addr string) net.Listener {
	t.Helper()
	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	return l
}

func relay(from net.Conn, c testcontainers.Container) {
	defer func() { _ = from.Close() }()
	addr, err := c.PortEndpoint(context.Background(), "9222/tcp", "")
	if err != nil {
		return
	}
	to, err := (&net.Dialer{}).DialContext(context.Background(), "tcp", addr)
	if err != nil {
		return
	}
	defer func() { _ = to.Close() }()
	go func() {
		_, _ = io.Copy(to, from)
		_ = to.Close()
	}()
	_, _ = io.Copy(from, to)
}

// site is a page on this machine, as the browser's container reaches it.
func site(t *testing.T) string {
	t.Helper()
	l := listen(t, "0.0.0.0:0")
	srv := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Server", "nginx/1.24.0")
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, "<html><title>caf\xe9 of "+r.UserAgent()+"</title><h1>Hello</h1></html>")
	})}
	go func() { _ = srv.Serve(l) }()
	t.Cleanup(func() { _ = srv.Close() })
	return fromBrowser(l)
}

// fromBrowser is a port of this machine, as a page of the browser names it.
func fromBrowser(l net.Listener) string {
	_, port, _ := net.SplitHostPort(l.Addr().String())
	return "http://host.docker.internal:" + port + "/"
}

// What a render needs of the library, on a real browser. How a failure reads is
// the library's text and Chrome's: only they can say it still does.
func TestARenderInARealBrowser(t *testing.T) {
	browser, page := startChrome(t), site(t)
	c := &Client{
		Browsers: []string{browser.url}, Concurrency: 2, Timeout: 30 * time.Second, PageTimeout: 10 * time.Second,
		UserAgent: "Recon/1.0", Log: slog.New(slog.DiscardHandler),
	}
	defer c.Close()
	version, err := c.Health(t.Context())
	if err != nil || version == "" {
		t.Fatalf("health = %q, %v", version, err)
	}

	rendered := func(when string) {
		t.Helper()
		r, err := c.Scan(t.Context(), page)
		if err != nil {
			t.Fatalf("%s: %v", when, err)
		}
		d := Normalize(r)
		if len(d.Chain) != 1 || d.Chain[0].StatusCode != 200 || !strings.HasSuffix(d.Chain[0].Title, "of Recon/1.0") || r.Version != version {
			t.Errorf("%s: chain %+v, version %q", when, d.Chain, r.Version)
		}
		if len(d.Technologies) != 1 || d.Technologies[0].Name != "Nginx" || d.Technologies[0].Version != "1.24.0" {
			t.Errorf("%s: technologies = %+v", when, d.Technologies)
		}
		if r.Screenshot == nil {
			t.Fatalf("%s: no screenshot", when)
		}
		if _, err := Prepare(*r.Screenshot, 70); err != nil {
			t.Errorf("%s: screenshot: %v", when, err)
		}
	}
	rendered("first")

	closed := listen(t, "0.0.0.0:0")
	_ = closed.Close()
	for url, reason := range map[string]string{
		fromBrowser(closed):       "connection_refused",
		"http://nothing.invalid/": "name_not_resolved",
	} {
		if _, err := c.Scan(t.Context(), url); !errors.Is(err, ErrUnreachable) || Reason(err) != reason {
			t.Errorf("%s = %v, want %s", url, err, reason)
		}
	}

	// Down, the browser says nothing about the target. Back, it is used again
	// without a new client.
	if err := browser.Stop(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Health(t.Context()); err == nil {
		t.Error("the browser is down, and reads as healthy")
	}
	if _, err := c.Scan(t.Context(), page); err == nil || errors.Is(err, ErrUnreachable) {
		t.Errorf("a scan without its browser = %v, want a fault of the renderer", err)
	}
	if err := browser.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Health(t.Context()); err != nil {
		t.Errorf("the browser is back: %v", err)
	}
	rendered("after a restart of the browser")
}
