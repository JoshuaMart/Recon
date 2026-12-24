package render

import (
	"encoding/json"
	"net/url"
	"slices"
	"strings"

	"github.com/JoshuaMart/fingerprinter/model"
	"github.com/google/uuid"

	"github.com/JoshuaMart/recon/internal/fingerprint"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// current projects a render onto asset_current, for search.
func current(id uuid.UUID, d fingerprint.Data, techs []model.Technology) sqlcgen.SetRenderCurrentParams {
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
	for _, t := range techs {
		if strings.EqualFold(t.Category, "WAF") {
			name := strings.ToLower(t.Name)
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
	return sqlcgen.SetRenderCurrentParams{
		AssetID: id, RedirectHosts: set(redirectHosts), HeaderNames: set(headerNames), CookieNames: d.CookieNames,
		ScriptHashes: set(scriptHashes), FaviconHash: optStr(d.FaviconHash), ExternalHosts: d.ExternalHosts,
		WebSockets: d.WebSockets, HasRobots: &robots, HasSitemap: &sitemap, HasLlmsTxt: &llms, Waf: waf,
		Headers: headers,
	}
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
