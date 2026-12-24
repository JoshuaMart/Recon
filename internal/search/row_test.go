package search

import "testing"

func TestRowURL(t *testing.T) {
	service := func(scheme, host string, port int32) Row {
		return Row{Kind: "service", Scheme: &scheme, Host: host, Port: &port}
	}
	for want, r := range map[string]Row{
		"https://a.test/":        service("https", "a.test", 443),
		"http://a.test/":         service("http", "a.test", 80),
		"https://a.test:80/":     service("https", "a.test", 80),
		"http://a.test:8080/":    service("http", "a.test", 8080),
		"https://[2001:db8::1]/": service("https", "2001:db8::1", 443),
		"https://a.test/portal":  {Kind: "url", Key: "https://a.test/portal"},
	} {
		if got := r.URL(); got != want {
			t.Errorf("%s = %q, want %q", r.Kind, got, want)
		}
	}
	// A database answers on its port and has no page to open.
	port := int32(5432)
	for _, r := range []Row{{Kind: "service", Host: "db.test", Port: &port}, {Kind: "fqdn", Host: "a.test"}} {
		if got := r.URL(); got != "" {
			t.Errorf("%s without HTTP = %q, want none", r.Kind, got)
		}
	}
}
