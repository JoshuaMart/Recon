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
	c := current(Target{AssetID: uuid.New(), Host: "a.example.com", Port: 443}, fingerprint.Data{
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

// The status shown is the service's own: the page of another host or port would
// read as this one's, and Chrome's redirect to HTTPS was never sent by anyone.
func TestTheBrowsersAnswerIsTheOneOfTheService(t *testing.T) {
	hop := func(url string, status int, title string) fingerprint.HopData {
		return fingerprint.HopData{URL: url, StatusCode: status, Title: title}
	}
	madeUp := fingerprint.HopData{URL: "http://a.example.com/", StatusCode: 307, Headers: map[string]string{"non-authoritative-reason": "HSTS"}}
	for name, tc := range map[string]struct {
		port   int
		chain  []fingerprint.HopData
		status int32 // 0 for none
		title  string
	}{
		"a page":                  {443, []fingerprint.HopData{hop("https://a.example.com/", 200, "Home")}, 200, "Home"},
		"a page after a redirect": {443, []fingerprint.HopData{hop("https://a.example.com/", 302, ""), hop("https://a.example.com/login", 200, "Login")}, 200, "Login"},
		"a refusal, no title":     {443, []fingerprint.HopData{hop("https://a.example.com/", 403, "")}, 403, ""},
		"another host":            {443, []fingerprint.HopData{hop("https://a.example.com/", 301, "Moved"), hop("https://b.example.com/", 200, "B")}, 301, "Moved"},
		"another port":            {80, []fingerprint.HopData{hop("http://a.example.com/", 301, ""), hop("https://a.example.com/", 200, "Home")}, 301, ""},
		"a written port":          {8443, []fingerprint.HopData{hop("https://A.example.com:8443/", 200, "Admin")}, 200, "Admin"},
		"back from an SSO":        {443, []fingerprint.HopData{hop("https://a.example.com/", 302, ""), hop("https://sso.example.com/", 302, ""), hop("https://a.example.com/in", 200, "In")}, 200, "In"},
		"Chrome's own redirect":   {80, []fingerprint.HopData{madeUp, hop("https://a.example.com/", 200, "Home")}, 0, ""},
		"no answer":               {443, nil, 0, ""},
	} {
		t.Run(name, func(t *testing.T) {
			c := current(Target{AssetID: uuid.New(), Host: "a.example.com", Port: tc.port}, fingerprint.Data{Chain: tc.chain}, nil)
			var status int32
			title := ""
			if c.BrowserStatus != nil {
				status = *c.BrowserStatus
			}
			if c.BrowserTitle != nil {
				title = *c.BrowserTitle
			}
			if status != tc.status || title != tc.title {
				t.Errorf("%d %q, want %d %q", status, title, tc.status, tc.title)
			}
		})
	}
}
