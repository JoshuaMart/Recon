package ingest

import (
	"reflect"
	"slices"
	"testing"
)

// What normalization leaves is what is compared: a difference it lets through
// is a change recorded on every pass, one it hides is a change never seen.

func TestNormalizeDNS(t *testing.T) {
	got := normalizeDNS(Host{
		Status: "live", Reason: "x",
		Addresses: []string{"93.184.216.35", "::ffff:93.184.216.34", "93.184.216.34", "not an address"},
		CNAME:     []string{"Z.Example.NET.", "a.example.net", "bad name"},
	})
	want := DNSData{
		Status: "live", Reason: "x",
		Addresses: []string{"93.184.216.34", "93.184.216.35"},
		CNAME:     []string{"z.example.net", "a.example.net"}, // a chain keeps its order
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestNormalizeTCP(t *testing.T) {
	open := func(p int) Port { return Port{Port: p, State: "open"} }
	got := normalizeTCP(Host{
		Scan:  &Scan{Scanned: 9, Open: 3, Refused: 3, Filtered: 2, Unknown: 1},
		Ports: []Port{open(8080), open(443), open(8080), open(0), open(70000), {Port: 22, State: "closed"}},
		CDN:   []CDN{{Name: "Fastly", ScanLimited: true}, {Name: "Cloudflare"}, {Name: "FASTLY"}},
	})
	want := TCPData{
		Scanned: 9, Open: 3, Refused: 3, Filtered: 2, Unknown: 1,
		OpenPorts: []int{443, 8080}, ScanLimited: true, CDN: []string{"cloudflare", "fastly"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestNormalizeHTTP(t *testing.T) {
	got := normalizeHTTP(&HTTP{
		Scheme: "HTTPS", StatusCode: 200, Title: " Home\n", Server: " nginx ", RedirectUnfollowed: true,
		FinalURL:  "https://WWW.example.com:443/login/?session=1#top",
		Redirects: []string{"https://www.example.com/z?t=1", "https://www.example.com/a", "javascript:void(0)"},
		TLS: &TLS{
			SubjectCN: "WWW.example.com", Issuer: "R3", NotAfter: "2026-06-01T00:00:00Z", CertSPKIHash: "9F86D0",
			SANs: []string{"www.example.com", "API.example.com.", "api.example.com"},
		},
	})
	want := HTTPData{
		Scheme: "https", StatusCode: 200, Title: "Home", Server: "nginx", RedirectUnfollowed: true,
		FinalURL:  "https://www.example.com/login",
		Redirects: []string{"https://www.example.com/z", "https://www.example.com/a"}, // a chain keeps its order
		TLS: &TLSData{
			SubjectCN: "www.example.com", Issuer: "R3", NotAfter: "2026-06-01T00:00:00Z", CertSPKIHash: "9f86d0",
			SANs: []string{"api.example.com", "www.example.com"},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v %+v\nwant %+v %+v", got, got.TLS, want, want.TLS)
	}
}

// A port the sweep cannot speak for stays known as open. One it tried and did
// not list, on a host that answered, is closed.
func TestCarryPorts(t *testing.T) {
	ports := []int{22, 80, 443, 8080}
	for _, tc := range []struct {
		name       string
		old, d     TCPData
		conclusive bool
		unseen     []int
	}{
		{"nothing answered", TCPData{OpenPorts: []int{8080, 22}}, TCPData{}, false, []int{22, 8080}},
		{"another port answered", TCPData{OpenPorts: []int{22, 8080}}, TCPData{OpenPorts: []int{22}}, true, nil},
		{"a port the run does not sweep", TCPData{OpenPorts: []int{9443}}, TCPData{OpenPorts: []int{22}}, true, []int{9443}},
		{"a CDN swept on two ports", TCPData{OpenPorts: []int{80, 8080}}, TCPData{OpenPorts: []int{443}, ScanLimited: true}, true, []int{8080}},
		{"already unseen, and still", TCPData{UnseenPorts: []int{8080}}, TCPData{}, false, []int{8080}},
		{"unseen, then found", TCPData{UnseenPorts: []int{8080}}, TCPData{OpenPorts: []int{8080}}, true, nil},
		{"unseen, then closed", TCPData{UnseenPorts: []int{8080}}, TCPData{OpenPorts: []int{22}}, true, nil},
	} {
		tc.d.carryPorts(tc.old, tc.conclusive, tc.d.swept(ports))
		if !slices.Equal(tc.d.UnseenPorts, tc.unseen) {
			t.Errorf("%s: unseen %v, want %v", tc.name, tc.d.UnseenPorts, tc.unseen)
		}
	}
}
