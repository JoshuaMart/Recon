package config

import (
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/knadh/koanf/parsers/yaml"
)

const key = "0123456789abcdef0123456789abcdef"

func TestLoadMergesFileThenEnvironment(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yml")
	yml := "api_key: " + key + "\ndatabase:\n  url: postgres://file\nlog:\n  level: debug\n"
	if err := os.WriteFile(path, []byte(yml), 0o600); err != nil {
		t.Fatal(err)
	}

	c, err := load(path, []string{
		"RECON_DATABASE__URL=postgres://env",
		"RECON_PUBLIC_URL=https://recon.example",
		"OTHER_VAR=ignored",
	})
	if err != nil {
		t.Fatal(err)
	}

	if c.Database.URL != "postgres://env" {
		t.Errorf("database.url = %q, the environment must win over the file", c.Database.URL)
	}
	if c.Log.Level != "debug" {
		t.Errorf("log.level = %q, the file must win over the defaults", c.Log.Level)
	}
	if c.Log.Format != "json" {
		t.Errorf("log.format = %q, the default must survive", c.Log.Format)
	}
	if c.PublicURL != "https://recon.example" {
		t.Errorf("public_url = %q, a single underscore must stay inside the key", c.PublicURL)
	}
}

func TestDurationsFromTheEnvironment(t *testing.T) {
	c, err := load("", []string{
		"RECON_API_KEY=" + key, "RECON_DATABASE__URL=postgres://x",
		"RECON_SCOPES_EXTRACTOR__INTERVAL=15m",
	})
	if err != nil {
		t.Fatal(err)
	}
	if c.ScopesExtractor.Interval.String() != "15m0s" {
		t.Errorf("interval = %v", c.ScopesExtractor.Interval)
	}
}

// The stacks give the browsers in a variable, which has no other way to hold a list.
func TestAListOfTextsFromTheEnvironment(t *testing.T) {
	for value, want := range map[string][]string{
		"http://chrome-1:9222,http://chrome-2:9222": {"http://chrome-1:9222", "http://chrome-2:9222"},
		"http://chrome-1:9222":                      {"http://chrome-1:9222"},
		"":                                          {}, // renders off
	} {
		c, err := load("", []string{"RECON_API_KEY=" + key, "RECON_DATABASE__URL=postgres://x", "RECON_RENDER__BROWSERS=" + value})
		if err != nil || !slices.Equal(c.Render.Browsers, want) {
			t.Errorf("%q = %q, %v, want %q", value, c.Render.Browsers, err, want)
		}
	}
}

func TestMissingFileIsAnError(t *testing.T) {
	// Valid but for the file: falling back to the defaults would start.
	_, err := load(filepath.Join(t.TempDir(), "absent.yml"), []string{"RECON_API_KEY=" + key, "RECON_DATABASE__URL=postgres://x"})
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("err = %v, want the missing file", err)
	}
}

// The example file documents every setting with its default, so it must decode
// to exactly the defaults.
func TestExampleFileMatchesDefaults(t *testing.T) {
	c, err := load(filepath.Join("..", "..", "config.example.yml"), []string{
		"RECON_API_KEY=" + key, "RECON_DATABASE__URL=postgres://x",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := Defaults()
	want.APIKey, want.Database.URL = key, "postgres://x"
	if !reflect.DeepEqual(c.Config, want) {
		t.Errorf("config.example.yml decodes to %+v, defaults are %+v", c.Config, want)
	}
}

func TestPublicLeavesSecretsOut(t *testing.T) {
	c := Defaults()
	c.APIKey, c.Database.URL = "secret-key-1", "postgres://u:secret-db-2@db/recon"
	c.ScopesExtractor.APIKey, c.FastRecon.APIToken = "secret-se-3", "secret-fr-4"
	c.Notify.DiscordURL, c.Notify.WebhookURL = "https://discord.test/secret-dc-5", "https://hook.test/secret-wh-6"
	c.Notify.WebhookHeader, c.Runner.SecretKey = "X-Token: secret-wh-7", "secret-scw-8"
	b, err := json.Marshal(c.Public())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "secret-") {
		t.Fatalf("a secret reached the settings page: %s", b)
	}
	if !strings.Contains(string(b), `"api_key":{"set":true}`) {
		t.Fatalf("whether the key is set is missing: %s", b)
	}
}

// A new secret is only hidden by its tag, which is easily forgotten.
func TestASettingNamedLikeASecretIsHidden(t *testing.T) {
	named := regexp.MustCompile(`(key|token|secret|password|header)$`)
	found := 0
	for path, v := range flat("", Defaults().Public()) {
		if !named.MatchString(path) {
			continue
		}
		found++
		if _, hidden := v.(map[string]bool); !hidden {
			t.Errorf("%s is shown on the settings page: tag it secret", path)
		}
	}
	if found == 0 {
		t.Error("no setting is named like a secret: this test proves nothing")
	}
}

// The example file, the settings and the settings page name the same ones: a new
// setting cannot be left out of the file, nor a removed one stay in it.
func TestTheExampleFileListsEverySetting(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "config.example.yml"))
	if err != nil {
		t.Fatal(err)
	}
	example, err := yaml.Parser().Unmarshal(b)
	if err != nil {
		t.Fatal(err)
	}
	inFile, onPage := flat("", example), flat("", Defaults().Public())
	if len(inFile) < 40 {
		t.Fatalf("%d settings read from the file", len(inFile))
	}
	for k := range inFile {
		if _, ok := onPage[k]; !ok {
			t.Errorf("%s is in config.example.yml but is not a setting shown on the page", k)
		}
	}
	for k := range onPage {
		if _, ok := inFile[k]; !ok {
			t.Errorf("%s is a setting, but not in config.example.yml", k)
		}
	}
}

// flat gives each setting's value its path. A secret is a value too.
func flat(prefix string, m map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		if section, ok := v.(map[string]any); ok {
			maps.Copy(out, flat(prefix+k+".", section))
			continue
		}
		out[prefix+k] = v
	}
	return out
}
