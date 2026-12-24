package fingerprint

import (
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func anywhere(netip.Addr) bool { return false }

func get(t *testing.T, c *http.Client, url string) (status int, err error) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	return res.StatusCode, nil
}

// The target chooses where its names point. Recon reaches the database, which
// the probes of a page must not.
func TestProbesStayOffTheNetworksOfRecon(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits++ }))
	defer srv.Close()
	if _, err := get(t, probeClient("Recon/1.0", attached), srv.URL); err == nil || hits != 0 {
		t.Errorf("a probe reached this machine: %v, %d requests", err, hits)
	}
	if _, err := get(t, probeClient("Recon/1.0", anywhere), srv.URL); err != nil || hits != 1 {
		t.Errorf("the same probe, not refused = %v, %d requests", err, hits)
	}
}

func TestAttached(t *testing.T) {
	want := map[string]bool{
		"127.0.0.1": true, "::1": true, "0.0.0.0": true, "169.254.169.254": true, "fe80::1": true,
		"93.184.215.14": false, "2606:2800:21f:cb07::1": false,
	}
	// Every network this machine is on, by its neighbors.
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil {
			want[n.IP.Mask(n.Mask).String()] = true
		}
	}
	for ip, attachedTo := range want {
		if got := attached(netip.MustParseAddr(ip)); got != attachedTo {
			t.Errorf("attached(%s) = %v, want %v", ip, got, attachedTo)
		}
	}
}

func TestProbesKeepToTheirHost(t *testing.T) {
	var agent string
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("a redirect to another host was followed") }))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		agent = r.UserAgent()
		switch r.URL.Path {
		case "/moved":
			http.Redirect(w, r, "/here", http.StatusFound)
		case "/away":
			http.Redirect(w, r, other.URL, http.StatusFound)
		}
	}))
	defer srv.Close()
	c := probeClient("Recon/1.0", anywhere)
	for path, status := range map[string]int{"/moved": http.StatusOK, "/away": http.StatusFound} {
		got, err := get(t, c, srv.URL+path)
		if err != nil {
			t.Fatal(err)
		}
		if got != status || agent != "Recon/1.0" {
			t.Errorf("%s = %d as %q, want %d as Recon/1.0", path, got, agent, status)
		}
	}
}
