package render

import (
	"encoding/json"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/JoshuaMart/fingerprinter/model"

	"github.com/JoshuaMart/recon/internal/fingerprint"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// current projects a render onto asset_current, for search.
func current(t Target, d fingerprint.Data, techs []model.Technology) sqlcgen.SetRenderCurrentParams {
	var redirectHosts, headerNames, scriptHashes []string
	for _, h := range d.Chain {
		if u, err := url.Parse(h.URL); err == nil && u.Hostname() != "" {
			redirectHosts = append(redirectHosts, strings.ToLower(u.Hostname()))
		}
		for name := range h.Headers {
			headerNames = append(headerNames, name)
		}
	}
	for _, s := range d.Scripts {
		if s.Hash != "" {
			scriptHashes = append(scriptHashes, s.Hash)
		}
	}
	var waf *string
	for _, tech := range techs {
		if strings.EqualFold(tech.Category, "WAF") {
			name := strings.ToLower(tech.Name)
			waf = &name
			break
		}
	}
	robots, llms, sitemap := d.Robots, d.LLMsTXT, d.Sitemap != ""
	// The last hop's headers, for header.<name> filters: the page that answered.
	var headers []byte
	if len(d.Chain) > 0 {
		headers, _ = json.Marshal(d.Chain[len(d.Chain)-1].Headers)
	}
	status, title := fromService(t, d.Chain)
	return sqlcgen.SetRenderCurrentParams{
		AssetID: t.AssetID, RedirectHosts: set(redirectHosts), HeaderNames: set(headerNames), CookieNames: d.CookieNames,
		ScriptHashes: set(scriptHashes), FaviconHash: optStr(d.FaviconHash), ExternalHosts: d.ExternalHosts,
		WebSockets: d.WebSockets, HasRobots: &robots, HasSitemap: &sitemap, HasLlmsTxt: &llms, Waf: waf,
		Headers: headers, BrowserStatus: status, BrowserTitle: title,
	}
}

// fromService is the last answer the browser got from the target itself, nil
// when there is none. Another host or port is another service, whose page would
// read as this one's: a redirect there is the answer. Chrome also makes up a
// redirect of its own, to HTTPS, which the target never sent. The migration that
// added the columns applies the same rule.
func fromService(t Target, chain []fingerprint.HopData) (status *int32, title *string) {
	for _, h := range slices.Backward(chain) {
		u, err := url.Parse(h.URL)
		if err != nil || h.StatusCode <= 0 || !strings.EqualFold(u.Hostname(), t.Host) || port(u) != t.Port {
			continue
		}
		if _, internal := h.Headers["non-authoritative-reason"]; internal {
			continue
		}
		code := int32(h.StatusCode) //nolint:gosec // an HTTP status
		return &code, optStr(h.Title)
	}
	return nil, nil
}

// port is the port a URL reaches, written or not.
func port(u *url.URL) int {
	if p, err := strconv.Atoi(u.Port()); err == nil {
		return p
	}
	if u.Scheme == "https" {
		return 443
	}
	return 80
}

func set(in []string) []string {
	slices.Sort(in)
	return slices.Compact(in)
}

func optStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
