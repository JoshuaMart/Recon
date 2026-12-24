//go:build integration

package inventory_test

import (
	"context"
	"testing"

	"github.com/JoshuaMart/recon/internal/inventory"
)

// A URL is not reachable without its service, nor a service without its host:
// the lineage is what "why is this here" walks, and what a dead host takes along.
func TestDeclaringAURLDeclaresItsHostAndService(t *testing.T) {
	f := setup(t)
	d := f.declare(t, f.writer(apex), " https://Shop.example.com/cart/?id=1 ")
	if d.Kind != "url" || d.Key != "https://shop.example.com/cart" || !d.Created || d.Scope != "in_scope" || d.HostKey != "shop.example.com" {
		t.Errorf("declared = %+v", d)
	}
	if n := f.count(t, `SELECT count(*) FROM asset u
		JOIN asset s ON s.id = u.parent_asset_id AND s.kind = 'service' AND s.key = 'shop.example.com:443/tcp' AND s.port = 443 AND s.scheme = 'https'
		JOIN asset h ON h.id = s.parent_asset_id AND h.kind = 'fqdn' AND h.key = 'shop.example.com' AND h.parent_asset_id IS NULL
		WHERE u.kind = 'url' AND u.key = 'https://shop.example.com/cart'`); n != 1 {
		t.Error("the URL does not lead to its service, and the service to its host")
	}
	// Nothing has answered yet.
	if n := f.count(t, `SELECT count(*) FROM asset_current WHERE lifecycle = 'candidate'`); n != 3 {
		t.Errorf("%d candidates, want the 3 assets", n)
	}
	if again := f.declare(t, f.writer(apex), "https://shop.example.com/cart"); again.Created {
		t.Error("the same URL was created twice")
	}
}

func TestDeclaringAnAddress(t *testing.T) {
	for entry, want := range map[string]struct{ kind, key string }{
		"10.0.0.7":                     {"ip", "10.0.0.7"},
		"::ffff:10.0.0.8":              {"ip", "10.0.0.8"}, // the IPv4 machine, not a second one
		"https://[2606:4700::1]:8443/": {"url", "https://[2606:4700::1]:8443/"},
	} {
		f := setup(t)
		if d := f.declare(t, f.writer(), entry); d.Kind != want.kind || d.Key != want.key || d.HostKey != "" {
			t.Errorf("%s = %+v, want %s %s and no name to probe", entry, d, want.kind, want.key)
		}
		if n := f.count(t, `SELECT count(*) FROM asset WHERE kind = 'fqdn'`); n != 0 {
			t.Errorf("%s declared %d names", entry, n)
		}
	}
}

// One bad line of a pasted list is told, and does not cost the others.
func TestDeclaringWhatIsNoHostWritesNothing(t *testing.T) {
	f := setup(t)
	for _, entry := range []string{"10.0.0.0/24", "not a host", "ftp://example.com/", "https://localhost/", ""} {
		d, err := f.writer().Declare(context.Background(), entry, "manual")
		if err != nil || d.Error == "" || d.Created {
			t.Errorf("Declare(%q) = %+v, %v; want a refusal in the answer", entry, d, err)
		}
	}
	if n := f.count(t, `SELECT count(*) FROM asset`); n != 0 {
		t.Errorf("%d assets written", n)
	}
}

func TestServiceKeyBracketsIPv6(t *testing.T) {
	if got := inventory.ServiceKey("2606:4700::1", 443); got != "[2606:4700::1]:443/tcp" {
		t.Errorf("key = %s", got)
	}
}
