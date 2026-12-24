package ingest

import (
	"testing"

	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// The scanner is not trusted: a name it adds must not enter the inventory of a
// program it does not belong to.
func TestPerimeter(t *testing.T) {
	recon := &ingester{in: Input{Run: sqlcgen.Run{Kind: "recon"}, Apex: "example.com"}}
	for name, want := range map[string]bool{
		"example.com": true, "api.example.com": true, "a.b.example.com": true,
		"evilexample.com": false, "example.com.evil.net": false, "com": false,
	} {
		if got := recon.inPerimeter(name); got != want {
			t.Errorf("a recon of example.com, %s: %v, want %v", name, got, want)
		}
	}
	for _, kind := range []string{"verification", "candidate"} {
		g := &ingester{in: Input{Run: sqlcgen.Run{Kind: kind}}, targets: map[string]bool{"api.example.com": true}}
		if !g.inPerimeter("api.example.com") || g.inPerimeter("x.api.example.com") || g.inPerimeter("example.com") {
			t.Errorf("a %s run reaches its targets and nothing else", kind)
		}
	}
}
