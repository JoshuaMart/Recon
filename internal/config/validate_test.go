package config

import (
	"strings"
	"testing"
	"time"
)

// valid is the least a configuration needs.
func valid() Config {
	c := Defaults()
	c.APIKey, c.Database.URL = key, "postgres://x"
	return c
}

func TestEveryProblemIsReportedAtOnce(t *testing.T) {
	_, err := load("", []string{"RECON_LOG__LEVEL=loud", "RECON_PUBLIC_URL=recon.example"})
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, want := range []string{"api_key is required", "database.url is required", "public_url", "log.level"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%v does not mention %s", err, want)
		}
	}
}

// One wrong value is one problem, which names the setting.
func TestAWrongValueNamesItsSetting(t *testing.T) {
	if err := valid().Validate(); err != nil {
		t.Fatalf("the defaults are refused: %v", err)
	}
	for _, tc := range []struct {
		value string
		set   func(*Config)
		want  string
	}{
		{"a short key", func(c *Config) { c.APIKey = key[:31] }, "api_key must be at least 32 characters"},
		{"no scheme", func(c *Config) { c.PublicURL = "recon.example" }, "public_url"},
		{"another scheme", func(c *Config) { c.PublicURL = "ftp://recon.example" }, "public_url"},
		{"no address", func(c *Config) { c.HTTP.Addr = "" }, "http.addr"},
		{"an unknown format", func(c *Config) { c.Log.Format = "xml" }, "log.format"},

		{"a URL without its key", func(c *Config) { c.ScopesExtractor.URL = "http://scopes:4567" }, "scopes_extractor.api_key"},
		{"no scheme", func(c *Config) { c.ScopesExtractor.URL, c.ScopesExtractor.APIKey = "scopes:4567", "k" }, "scopes_extractor.url"},
		{"every second", func(c *Config) { c.ScopesExtractor.Interval = time.Second }, "scopes_extractor.interval"},
		{"no timeout", func(c *Config) { c.ScopesExtractor.Timeout = 0 }, "scopes_extractor.timeout"},
		// Zero would refuse every pass, and past 1 none: an empty answer would
		// archive every program.
		{"no removal", func(c *Config) { c.ScopesExtractor.MaxRemovedRatio = 0 }, "max_removed_ratio"},
		{"a percentage", func(c *Config) { c.ScopesExtractor.MaxRemovedRatio = 50 }, "max_removed_ratio"},

		{"always", func(c *Config) { c.Discovery.AutoScan = "always" }, "discovery.auto_scan"},
		{"no port", func(c *Config) { c.Discovery.Ports = nil }, "discovery.ports"},
		{"first port 0", func(c *Config) { c.Discovery.FirstPorts = []int{80, 0} }, "discovery.first_ports holds 0"},
		{"port 0", func(c *Config) { c.Discovery.Ports = []int{443, 0} }, "holds 0"},
		{"port 65536", func(c *Config) { c.Discovery.Ports = []int{65536} }, "holds 65536"},

		{"a URL without its token", func(c *Config) { c.FastRecon.URL = "http://fastrecon:8080" }, "fastrecon.api_token"},
		{"no scheme", func(c *Config) { c.FastRecon.URL, c.FastRecon.APIToken = "fastrecon:8080", "t" }, "fastrecon.url"},
		{"a short budget", func(c *Config) { c.FastRecon.Timeout = time.Second }, "fastrecon.timeout"},
		{"no slot", func(c *Config) { c.FastRecon.Slots = 0 }, "fastrecon.slots"},

		// These decide how often every target is probed.
		{"no batch", func(c *Config) { c.Verification.Batch = 0 }, "verification"},
		{"a resolve each second", func(c *Config) { c.Verification.Resolve = time.Second }, "verification"},
		{"a full each second", func(c *Config) { c.Verification.Full = time.Second }, "verification"},
		{"the dormant each second", func(c *Config) { c.Verification.Dormant = time.Second }, "verification"},
		{"archived at once", func(c *Config) { c.Verification.ArchiveAfter = 0 }, "verification"},

		{"no scheme", func(c *Config) { c.Render.Browsers = []string{"http://chrome-1:9222", "chrome-2:9222"} }, `render.browsers holds "chrome-2:9222"`},
		{"a websocket", func(c *Config) { c.Render.Browsers = []string{"ws://chrome:9222"} }, "render.browsers"},
		{"no user agent", func(c *Config) { c.Render.UserAgent = "" }, "render.user_agent"},
		{"none in flight", func(c *Config) { c.Render.Concurrency = 0 }, "render:"},
		{"no timeout", func(c *Config) { c.Render.Timeout = 0 }, "render:"},
		{"a page longer than its render", func(c *Config) { c.Render.PageTimeout = c.Render.Timeout + 1 }, "render:"},
		{"a render each minute", func(c *Config) { c.Render.Periodic = time.Minute }, "render:"},
		{"a retry each second", func(c *Config) { c.Render.Retry = time.Second }, "render:"},

		{"no directory", func(c *Config) { c.Screenshots.Dir = "" }, "screenshots"},
		{"quality 0", func(c *Config) { c.Screenshots.Quality = 0 }, "screenshots"},
		{"quality 101", func(c *Config) { c.Screenshots.Quality = 101 }, "screenshots"},
		{"none kept", func(c *Config) { c.Screenshots.Keep = 0 }, "screenshots"},
		{"a percentage", func(c *Config) { c.Screenshots.DiskThreshold = 90 }, "screenshots"},

		{"http", func(c *Config) { c.CT.URL = "http://certstream:8080" }, "ct.url"},
		{"no name", func(c *Config) { c.CT.MaxPerHour = 0 }, "ct:"},
		{"read again each second", func(c *Config) { c.CT.Reload = time.Second }, "ct:"},

		{"no scheme", func(c *Config) { c.Notify.DiscordURL = "discord.test/secret" }, "notify.discord_url"},
		{"no scheme", func(c *Config) { c.Notify.WebhookURL = "hook.test/secret" }, "notify.webhook_url"},
		{"a header without a value", func(c *Config) { c.Notify.WebhookHeader = "secret:" }, "notify.webhook_header"},
		{"a header without a name", func(c *Config) { c.Notify.WebhookHeader = ": secret" }, "notify.webhook_header"},
		{"announced at once", func(c *Config) { c.Notify.BrokenAfter = 0 }, "notify.broken_after"},
	} {
		c := valid()
		tc.set(&c)
		err := c.Validate()
		if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "\n") {
			t.Errorf("%s: %v, want one problem naming %s", tc.value, err, tc.want)
			continue
		}
		// What notifications go through may hold a token, and this error is logged.
		if strings.Contains(err.Error(), "secret") {
			t.Errorf("%s: the error shows the value: %v", tc.value, err)
		}
	}
}

func TestRunnerValidation(t *testing.T) {
	const incomplete, callback = "region, job_id and secret_key go together", "must be an https URL"
	for _, tc := range []struct {
		name string
		set  func(*Config)
		want string // empty when it is accepted
	}{
		{"complete", func(*Config) {}, ""},
		{"no secret", func(c *Config) { c.Runner.SecretKey = "" }, incomplete},
		{"no job", func(c *Config) { c.Runner.JobID = "" }, incomplete},
		{"half set under serve", func(c *Config) { c.Runner.Provider, c.Runner.Region = "serve", "" }, incomplete},
		{"complete under serve", func(c *Config) { c.Runner.Provider = "serve" }, ""},
		{"nothing under serve", func(c *Config) {
			c.Runner.Provider, c.Runner.Region, c.Runner.JobID, c.Runner.SecretKey, c.PublicURL = "serve", "", "", "", "http://recon.example"
		}, ""},
		{"an unknown provider", func(c *Config) { c.Runner.Provider = "lambda" }, `runner.provider "lambda"`},
		{"an http endpoint", func(c *Config) { c.Runner.Endpoint = "http://api.scaleway.test" }, "runner.endpoint"},
		// The run tokens travel with every call.
		{"an http callback", func(c *Config) { c.Runner.CallbackURL = "http://vps.example:8080" }, callback},
		{"an http public_url as the callback", func(c *Config) { c.PublicURL = "http://recon.example" }, callback},
		{"an http callback to localhost", func(c *Config) { c.Runner.CallbackURL = "http://localhost:8080" }, ""},
		{"an http callback to 127.0.0.1", func(c *Config) { c.Runner.CallbackURL = "http://127.0.0.1:8080" }, ""},
		{"a name that starts like localhost", func(c *Config) { c.Runner.CallbackURL = "http://localhost.example" }, callback},
		{"no slot", func(c *Config) { c.Runner.Slots = 0 }, "runner: slots"},
	} {
		c := valid()
		c.PublicURL = "https://recon.example"
		c.Runner.Provider, c.Runner.Region, c.Runner.JobID, c.Runner.SecretKey = "scaleway", "fr-par", "job", "secret"
		tc.set(&c)
		err := c.Validate()
		if tc.want == "" && err != nil {
			t.Errorf("%s: refused: %v", tc.name, err)
		}
		if tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
			t.Errorf("%s: %v, want %q", tc.name, err, tc.want)
		}
	}
}

// Joined to a path, a trailing slash would make a URL the API does not have.
func TestCallbackBase(t *testing.T) {
	c := Config{PublicURL: "https://recon.example/"}
	if got := c.CallbackBase(); got != "https://recon.example" {
		t.Errorf("from public_url = %s", got)
	}
	c.Runner.CallbackURL = "https://jobs.example/recon/"
	if got := c.CallbackBase(); got != "https://jobs.example/recon" {
		t.Errorf("from callback_url = %s", got)
	}
}
