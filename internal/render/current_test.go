package render

import (
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/JoshuaMart/recon/internal/fingerprint"
)

// Search reads the redirect hosts and the header names of the whole chain, and
// the header values of the page that answered.
func TestCurrentReadsTheChain(t *testing.T) {
	c := current(uuid.New(), fingerprint.Data{
		Chain: []fingerprint.HopData{
			{URL: "https://a.example.com/", Headers: map[string]string{"location": "https://login.example.com/", "server": "nginx"}},
			{URL: "https://login.example.com/", Headers: map[string]string{"server": "envoy", "x-powered-by": "PHP/8.1"}},
			{URL: "https://login.example.com/home", Headers: map[string]string{"server": "apache"}},
		},
		Scripts: []fingerprint.ScriptData{{URL: "b.js", Hash: "bb"}, {URL: "a.js", Hash: "aa"}, {URL: "again.js", Hash: "aa"}, {URL: "blocked.js"}},
		Sitemap: "https://a.example.com/sitemap.xml",
	}, nil)
	if want := []string{"a.example.com", "login.example.com"}; !slices.Equal(c.RedirectHosts, want) {
		t.Errorf("redirect hosts = %v, want %v", c.RedirectHosts, want)
	}
	if want := []string{"location", "server", "x-powered-by"}; !slices.Equal(c.HeaderNames, want) {
		t.Errorf("header names = %v, want %v", c.HeaderNames, want)
	}
	if want := `{"server":"apache"}`; string(c.Headers) != want {
		t.Errorf("headers = %s, want %s", c.Headers, want)
	}
	if want := []string{"aa", "bb"}; !slices.Equal(c.ScriptHashes, want) {
		t.Errorf("script hashes = %v, want %v", c.ScriptHashes, want)
	}
	if !*c.HasSitemap || *c.HasRobots || *c.HasLlmsTxt || c.FaviconHash != nil || c.Waf != nil {
		t.Errorf("sitemap %v, robots %v, llms.txt %v, favicon %v, waf %v: want the sitemap only", *c.HasSitemap, *c.HasRobots, *c.HasLlmsTxt, c.FaviconHash, c.Waf)
	}
}
