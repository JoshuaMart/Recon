package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func loadFile(t *testing.T, yml string, environ ...string) Loaded {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yml")
	if err := os.WriteFile(path, []byte(yml), 0o600); err != nil {
		t.Fatal(err)
	}
	l, err := load(path, append(environ, "RECON_API_KEY="+key, "RECON_DATABASE__URL=postgres://x"))
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestASourceIsTheLastPlaceThatSetsAValue(t *testing.T) {
	l := loadFile(t, "log:\n  level: debug\n  format: text\n", "RECON_LOG__LEVEL=warn", "RECON_CT__URL=")
	for key, want := range map[string]string{
		"log.level":  fromEnvironment, // in both: the environment wins
		"log.format": fromFile,
		"ct.url":     fromEnvironment, // an empty variable is one
		"public_url": "",
	} {
		if got := l.sources[key]; got != want {
			t.Errorf("source of %s = %q, want %q", key, got, want)
		}
	}
}

// A misspelled name leaves the default in place: the page is the only one to say so.
func TestANameThatIsNoSettingIsReported(t *testing.T) {
	l := loadFile(t, `
log: {level: debug, colour: always}
verifcation: {enabled: true, batch: 5}
verification:
  dead_origins: [{name: x, servr: cloudflare}]
`, "RECON_LOG_LEVEL=hidden-value", "RECON_PUBLIC_URL=http://localhost", "OTHER=1")
	want := []Ignored{
		{"RECON_LOG_LEVEL", fromEnvironment},
		{"log.colour", fromFile},
		{"verifcation.batch", fromFile},
		{"verifcation.enabled", fromFile},
		{"verification.dead_origins[0].servr", fromFile},
	}
	if !slices.Equal(l.ignored, want) {
		t.Errorf("ignored = %v, want %v", l.ignored, want)
	}
	b, err := json.Marshal(l.Page())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "hidden-value") {
		t.Errorf("the page gives the value of an ignored name: %s", b)
	}
}

func TestThePageHoldsTheDefaultsAndNoSecret(t *testing.T) {
	b, err := json.Marshal(loadFile(t, "log: {level: debug}").Page())
	if err != nil {
		t.Fatal(err)
	}
	var page struct {
		Config, Defaults struct {
			Log    struct{ Level string }
			APIKey struct{ Set bool } `json:"api_key"`
		}
		Ignored []Ignored
	}
	if err := json.Unmarshal(b, &page); err != nil {
		t.Fatal(err)
	}
	if page.Config.Log.Level != "debug" || page.Defaults.Log.Level != "info" {
		t.Errorf("level = %q, default %q", page.Config.Log.Level, page.Defaults.Log.Level)
	}
	if !page.Config.APIKey.Set || page.Defaults.APIKey.Set || strings.Contains(string(b), key) {
		t.Errorf("the key is not shown as set only: %s", b)
	}
	if page.Ignored == nil {
		t.Error("ignored is null, not an empty list")
	}
}
