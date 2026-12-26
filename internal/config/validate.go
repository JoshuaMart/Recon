package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"slices"
	"strings"
	"time"
)

// problems collects what is wrong with a configuration, to report it at once.
type problems []error

// check records a problem unless ok.
func (p *problems) check(ok bool, format string, args ...any) {
	if !ok {
		*p = append(*p, fmt.Errorf(format, args...))
	}
}

// Validate reports every missing or malformed field at once.
func (c Config) Validate() error {
	var p problems
	p.check(c.APIKey != "", "api_key is required")
	p.check(c.APIKey == "" || len(c.APIKey) >= 32, "api_key must be at least 32 characters")
	p.check(c.Database.URL != "", "database.url is required")
	p.check(absolute(c.PublicURL, "http", "https"), "public_url %q must be an absolute http or https URL", c.PublicURL)
	p.check(c.HTTP.Addr != "", "http.addr is required")
	c.Log.validate(&p)
	c.ScopesExtractor.validate(&p)
	c.Discovery.validate(&p)
	c.FastRecon.validate(&p)
	c.Verification.validate(&p)
	c.Render.validate(&p)
	c.Screenshots.validate(&p)
	c.Runner.validate(&p, c.CallbackBase())
	c.CT.validate(&p)
	c.Notify.validate(&p)
	return errors.Join(p...)
}

func (l Log) validate(p *problems) {
	p.check(slices.Contains([]string{"debug", "info", "warn", "error"}, l.Level),
		"log.level %q is not one of debug, info, warn, error", l.Level)
	p.check(slices.Contains([]string{"json", "text"}, l.Format), "log.format %q is not one of json, text", l.Format)
}

func (s ScopesExtractor) validate(p *problems) {
	if s.URL != "" {
		p.check(absolute(s.URL, "http", "https"), "scopes_extractor.url %q must be an absolute http or https URL", s.URL)
		p.check(s.APIKey != "", "scopes_extractor.api_key is required when scopes_extractor.url is set")
	}
	p.check(s.Interval >= time.Minute, "scopes_extractor.interval must be at least 1m")
	p.check(s.Timeout > 0, "scopes_extractor.timeout must be positive")
	p.check(s.MaxRemovedRatio > 0 && s.MaxRemovedRatio <= 1,
		"scopes_extractor.max_removed_ratio %v must be in (0, 1]", s.MaxRemovedRatio)
}

func (d Discovery) validate(p *problems) {
	p.check(d.AutoScan == "off" || d.AutoScan == "on_new", "discovery.auto_scan %q is not off or on_new", d.AutoScan)
	p.check(len(d.Ports) > 0, "discovery.ports cannot be empty")
	for _, port := range d.Ports {
		p.check(port >= 1 && port <= 65535, "discovery.ports holds %d, not a port", port)
	}
	for _, port := range d.FirstPorts {
		p.check(port >= 1 && port <= 65535, "discovery.first_ports holds %d, not a port", port)
	}
}

func (f FastRecon) validate(p *problems) {
	if f.URL != "" {
		p.check(absolute(f.URL, "http", "https"), "fastrecon.url %q must be an absolute http or https URL", f.URL)
		p.check(f.APIToken != "", "fastrecon.api_token is required when fastrecon.url is set")
	}
	p.check(f.Timeout >= time.Minute, "fastrecon.timeout must be at least 1m")
	p.check(f.Slots >= 1, "fastrecon.slots must be at least 1")
}

func (v Verification) validate(p *problems) {
	cadence := min(v.Resolve, v.Full, v.Dormant)
	p.check(v.Batch >= 1 && cadence >= time.Minute && v.ArchiveAfter >= time.Hour,
		"verification: batch must be positive, cadences at least 1m, archive_after at least 1h")
}

func (r Render) validate(p *problems) {
	for _, b := range r.Browsers {
		p.check(absolute(b, "http"), "render.browsers holds %q, not an absolute http URL", b)
	}
	p.check(r.UserAgent != "", "render.user_agent is required")
	p.check(r.Concurrency >= 1 && r.PageTimeout >= time.Second && r.PageTimeout <= r.Timeout &&
		r.Periodic >= time.Hour && r.Retry >= time.Minute,
		"render: concurrency at least 1, page_timeout at least 1s and at most timeout, periodic at least 1h, retry at least 1m")
}

func (s Screenshots) validate(p *problems) {
	p.check(s.Dir != "" && s.Quality >= 1 && s.Quality <= 100 && s.Keep >= 1 && s.DiskThreshold > 0 && s.DiskThreshold <= 1,
		"screenshots: dir required, quality 1 to 100, keep at least 1, disk_threshold above 0 and at most 1")
}

// validate checks the runner. The Scaleway settings go together whenever one
// is set: with serve in effect they still follow the jobs started before.
func (r Runner) validate(p *problems, callback string) {
	p.check(r.Provider == "serve" || r.Provider == "scaleway", "runner.provider %q is not serve or scaleway", r.Provider)
	if r.Provider != "scaleway" && r.JobID == "" && r.SecretKey == "" {
		return
	}
	p.check(r.Region != "" && r.JobID != "" && r.SecretKey != "",
		"runner: region, job_id and secret_key go together, and scaleway needs them")
	p.check(absolute(r.Endpoint, "https"), "runner.endpoint %q must be an absolute https URL", r.Endpoint)
	// The run tokens travel with every call: never in clear across a network,
	// only to this machine.
	p.check(absolute(callback, "https") || (absolute(callback, "http") && loopback(callback)),
		"the callback %q must be an https URL (http only to localhost)", callback)
	p.check(r.Slots >= 1 && r.Grace >= time.Minute && r.ReportTimeout >= 30*time.Second,
		"runner: slots at least 1, grace at least 1m, report_timeout at least 30s")
}

func (c CT) validate(p *problems) {
	p.check(c.URL == "" || absolute(c.URL, "ws", "wss"), "ct.url %q must be an absolute ws or wss URL", c.URL)
	p.check(c.MaxPerHour >= 1 && c.Reload >= time.Minute, "ct: max_per_hour at least 1, reload at least 1m")
}

func (n Notify) validate(p *problems) {
	// These URLs may hold a token: name the setting, never print it.
	p.check(n.DiscordURL == "" || absolute(n.DiscordURL, "http", "https"), "notify.discord_url must be an absolute http or https URL")
	p.check(n.WebhookURL == "" || absolute(n.WebhookURL, "http", "https"), "notify.webhook_url must be an absolute http or https URL")
	if n.WebhookHeader != "" {
		name, value, _ := strings.Cut(n.WebhookHeader, ":")
		p.check(strings.TrimSpace(name) != "" && strings.TrimSpace(value) != "", "notify.webhook_header must be in 'Name: value' form")
	}
	p.check(n.BrokenAfter >= time.Minute, "notify.broken_after must be at least 1m")
}

// absolute says whether raw is a URL with a host and one of these schemes.
func absolute(raw string, schemes ...string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Host != "" && slices.Contains(schemes, u.Scheme)
}

// loopback says whether a URL points to this machine.
func loopback(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	ip := net.ParseIP(u.Hostname())
	return u.Hostname() == "localhost" || (ip != nil && ip.IsLoopback())
}
