package fingerprint

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"
)

const (
	probeTimeout   = 30 * time.Second
	probeRedirects = 10
)

// probeClient sends the few requests a render makes outside the browser: known
// paths, robots.txt, the favicon. They leave from Recon, which reaches what the
// browsers do not, the database first, while the target chooses where its names
// point: refused is asked about each address, once resolved.
func probeClient(userAgent string, refused func(netip.Addr) bool) *http.Client {
	dialer := &net.Dialer{
		Timeout: probeTimeout,
		Control: func(_, address string, _ syscall.RawConn) error {
			to, err := netip.ParseAddrPort(address)
			if err != nil {
				return err
			}
			if refused(to.Addr().Unmap()) {
				return fmt.Errorf("%s is on a network of Recon", to.Addr())
			}
			return nil
		},
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy, transport.DialContext = nil, dialer.DialContext
	return &http.Client{
		Timeout:   probeTimeout,
		Transport: withUserAgent{userAgent, transport},
		// Another host is another target, which this render is not about.
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= probeRedirects {
				return errors.New("too many redirects")
			}
			if req.URL.Host != via[0].URL.Host {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}
}

type withUserAgent struct {
	userAgent string
	next      http.RoundTripper
}

func (t withUserAgent) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Header.Get("User-Agent") == "" {
		req = req.Clone(req.Context())
		req.Header.Set("User-Agent", t.userAgent)
	}
	return t.next.RoundTrip(req)
}

// attached says whether an address is this machine, or on a network it has an
// interface on: in the Compose stacks, PostgreSQL and every other service. When
// the interfaces cannot be read, every address is.
func attached(ip netip.Addr) bool {
	if ip.IsLoopback() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() {
		return true
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return true
	}
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.Contains(ip.AsSlice()) {
			return true
		}
	}
	return false
}
