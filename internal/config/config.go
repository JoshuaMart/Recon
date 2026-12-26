// Package config loads the typed configuration: defaults in code, then a YAML
// file, then RECON_* environment variables. It is the only package that reads
// the environment.
package config

import (
	"strings"
	"time"
)

// Config is the whole configuration.
type Config struct {
	// PublicURL is how runs and the browser reach Recon.
	PublicURL       string          `koanf:"public_url"`
	APIKey          string          `koanf:"api_key" secret:"true"`
	HTTP            HTTP            `koanf:"http"`
	Database        Database        `koanf:"database"`
	Log             Log             `koanf:"log"`
	ScopesExtractor ScopesExtractor `koanf:"scopes_extractor"`
	Discovery       Discovery       `koanf:"discovery"`
	FastRecon       FastRecon       `koanf:"fastrecon"`
	Verification    Verification    `koanf:"verification"`
	Render          Render          `koanf:"render"`
	Screenshots     Screenshots     `koanf:"screenshots"`
	Notify          Notify          `koanf:"notify"`
	CT              CT              `koanf:"ct"`
	Runner          Runner          `koanf:"runner"`
	// GeoIPDir holds GeoLite2-ASN.mmdb and GeoLite2-City.mmdb. Without them,
	// ASN and country stay empty.
	GeoIPDir string `koanf:"geoip_dir"`
}

// Render is the browsers the Fingerprinter drives and the render cadences.
// Without a browser, renders stay due.
type Render struct {
	// Browsers are the CDP addresses of the Chromes, separated by commas in the
	// environment. Renders are spread over them.
	Browsers    []string      `koanf:"browsers"`
	UserAgent   string        `koanf:"user_agent"`   // of the browser and of the probes around a page
	Concurrency int           `koanf:"concurrency"`  // the most renders in flight, over all browsers
	Timeout     time.Duration `koanf:"timeout"`      // one render
	PageTimeout time.Duration `koanf:"page_timeout"` // the loading of one page of it
	Periodic    time.Duration `koanf:"periodic"`     // next render after a successful one
	Retry       time.Duration `koanf:"retry"`        // next render after the target did not answer
}

// Screenshots is where and how screenshots are kept.
type Screenshots struct {
	Dir     string `koanf:"dir"`
	Quality int    `koanf:"quality"` // JPEG quality, 1 to 100
	Keep    int    `koanf:"keep"`    // distinct screenshots kept per asset
	// DiskThreshold is the share of the screenshot filesystem in use past
	// which a health notification fires.
	DiskThreshold float64 `koanf:"disk_threshold"`
}

// Runner is where recon and verification runs go. serve keeps them on
// fastrecon serve; scaleway starts a Serverless Job per run. CT candidates
// always stay on serve.
type Runner struct {
	Provider  string `koanf:"provider"` // serve or scaleway
	Endpoint  string `koanf:"endpoint"` // the Scaleway API
	Region    string `koanf:"region"`
	JobID     string `koanf:"job_id"` // the job definition, created once outside Recon
	SecretKey string `koanf:"secret_key" secret:"true"`
	// CallbackURL is where a job reaches Recon; public_url when empty.
	CallbackURL string `koanf:"callback_url"`
	Slots       int    `koanf:"slots"` // jobs in flight at once
	// Grace is how long past its deadline a run's report token stays valid.
	Grace time.Duration `koanf:"grace"`
	// ReportTimeout is the job's wait for Recon to take its report.
	ReportTimeout time.Duration `koanf:"report_timeout"`
}

// CallbackBase is where a job reaches Recon.
func (c Config) CallbackBase() string {
	if c.Runner.CallbackURL != "" {
		return strings.TrimRight(c.Runner.CallbackURL, "/")
	}
	return strings.TrimRight(c.PublicURL, "/")
}

// CT is the Certificate Transparency feed. An empty URL leaves it off.
type CT struct {
	URL string `koanf:"url"` // the certstream websocket
	// MaxPerHour is how many names a program may gain from CT in an hour;
	// the overflow is counted, not created.
	MaxPerHour int           `koanf:"max_per_hour"`
	Reload     time.Duration `koanf:"reload"` // how often the apex set is read again
}

// Notify holds the channels notifications go to. With none, they are kept and
// listed on the settings page only.
type Notify struct {
	DiscordURL    string `koanf:"discord_url" secret:"true"`
	WebhookURL    string `koanf:"webhook_url" secret:"true"`    // such URLs commonly hold their token
	WebhookHeader string `koanf:"webhook_header" secret:"true"` // "Name: value", sent with each webhook call
	// BrokenAfter is how long a component fails before it is announced.
	BrokenAfter time.Duration `koanf:"broken_after"`
}

// Verification is the periodic probing of known hosts.
type Verification struct {
	Enabled bool `koanf:"enabled"`
	// Batch is the most hosts one run carries.
	Batch   int           `koanf:"batch"`
	Resolve time.Duration `koanf:"resolve"` // nominal resolve cadence
	Full    time.Duration `koanf:"full"`    // nominal full cadence
	Dormant time.Duration `koanf:"dormant"` // cadence of inactive and unobservable hosts
	// ArchiveAfter is how long an inactive or unobservable asset waits before
	// it leaves the scheduler.
	ArchiveAfter time.Duration `koanf:"archive_after"`
	// DeadOrigins are the pages a CDN serves when the origin is gone.
	DeadOrigins []DeadOrigin `koanf:"dead_origins"`
}

// DeadOrigin is one dead-origin signature. An empty field matches anything,
// and a signature with none set matches nothing.
type DeadOrigin struct {
	Name     string `koanf:"name"`
	Statuses []int  `koanf:"statuses"`
	Server   string `koanf:"server"` // substring, case-insensitive
	Title    string `koanf:"title"`  // substring, case-insensitive
}

// FastRecon is the `fastrecon serve` instance runs are sent to. An empty URL
// leaves runs queued.
type FastRecon struct {
	URL      string `koanf:"url"`
	APIToken string `koanf:"api_token" secret:"true"`
	// Timeout is the run's own budget, sent with every request.
	Timeout time.Duration `koanf:"timeout"`
	// Slots is how many runs may be in flight: one per serve instance.
	Slots int `koanf:"slots"`
}

// ScopesExtractor is the scope sync. An empty URL disables it, leaving manual
// programs only.
type ScopesExtractor struct {
	URL      string        `koanf:"url"`
	APIKey   string        `koanf:"api_key" secret:"true"`
	Interval time.Duration `koanf:"interval"`
	Timeout  time.Duration `koanf:"timeout"`
	// MaxRemovedRatio is the share of active synced programs one pass may
	// archive before the pass is refused as suspicious.
	MaxRemovedRatio float64 `koanf:"max_removed_ratio"`
}

// Discovery holds the recon settings.
type Discovery struct {
	// AutoScan is the default for programs that do not set their own: off or on_new.
	AutoScan string `koanf:"auto_scan"`
	// Ports is the port list every run scans, recon and verification alike.
	Ports []int `koanf:"ports"`
	// FirstPorts are the ones of Ports tried first: the others are scanned
	// only on an address that answers one. Empty scans them all everywhere,
	// and one that is not in Ports is not scanned.
	FirstPorts []int `koanf:"first_ports"`
}

// defaultPorts are the ports that can carry a finding: web entry points, admin
// consoles, stores, remote access.
var defaultPorts = []int{
	80, 443, 8080, 8443, 8000, 8090, 9000, 9443, 3000, 5000,
	2375, 2376, 6443, 10250, 15672, 5601, 8983, 9990, 2083, 2087,
	3306, 5432, 27017, 6379, 9200, 11211, 9042, 2379,
	3389, 5900, 1080, 3128,
}

// HTTP is the listener.
type HTTP struct {
	Addr string `koanf:"addr"`
}

// Database is the PostgreSQL connection.
type Database struct {
	URL string `koanf:"url" secret:"true"` // holds the password
}

// Log is the logger output.
type Log struct {
	Level  string `koanf:"level"`  // debug, info, warn, error
	Format string `koanf:"format"` // json, text
}

// Defaults is the configuration before any file or variable.
func Defaults() Config {
	return Config{
		PublicURL: "http://localhost:8080",
		HTTP:      HTTP{Addr: ":8080"},
		Log:       Log{Level: "info", Format: "json"},
		ScopesExtractor: ScopesExtractor{
			Interval: time.Hour, Timeout: time.Minute, MaxRemovedRatio: 0.5,
		},
		Discovery: Discovery{AutoScan: "off", Ports: defaultPorts, FirstPorts: []int{80, 443, 8080, 8443}},
		FastRecon: FastRecon{Timeout: 30 * time.Minute, Slots: 1},
		Render: Render{
			// A page and its capture share PageTimeout: at 15s a slow one lost its screenshot.
			Browsers: []string{}, UserAgent: "Recon/1.0", Concurrency: 20, Timeout: 90 * time.Second,
			PageTimeout: 30 * time.Second, Periodic: 21 * 24 * time.Hour, Retry: 6 * time.Hour,
		},
		Screenshots: Screenshots{Dir: "/data/screenshots", Quality: 70, Keep: 3, DiskThreshold: 0.9},
		Notify:      Notify{BrokenAfter: 5 * time.Minute},
		CT:          CT{MaxPerHour: 40, Reload: 5 * time.Minute},
		Runner: Runner{
			Provider: "serve", Endpoint: "https://api.scaleway.com", Slots: 4,
			Grace: 30 * time.Minute, ReportTimeout: 5 * time.Minute,
		},
		GeoIPDir: "/data/geoip",
		Verification: Verification{
			Enabled: true, Batch: 500, Resolve: 24 * time.Hour, Full: 72 * time.Hour,
			Dormant: 7 * 24 * time.Hour, ArchiveAfter: 30 * 24 * time.Hour,
			DeadOrigins: []DeadOrigin{{Name: "cloudflare origin down", Statuses: []int{521, 522, 523, 530}, Server: "cloudflare"}},
		},
	}
}
