package config

import (
	"fmt"
	"os"
	"strings"

	"github.com/go-viper/mapstructure/v2"
	"github.com/knadh/koanf/parsers/yaml"
	"github.com/knadh/koanf/providers/env/v2"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/providers/structs"
	"github.com/knadh/koanf/v2"
)

// envPrefix prefixes every environment override. A double underscore nests:
// RECON_DATABASE__URL sets database.url.
const envPrefix = "RECON_"

// Load merges the defaults, the file at path when it is not empty, and the
// environment, then validates the result.
func Load(path string) (Loaded, error) {
	return load(path, os.Environ())
}

func load(path string, environ []string) (Loaded, error) {
	k, inFile := koanf.New("."), koanf.New(".")
	if err := k.Load(structs.Provider(Defaults(), "koanf"), nil); err != nil {
		return Loaded{}, fmt.Errorf("defaults: %w", err)
	}
	if path != "" {
		if err := inFile.Load(file.Provider(path), yaml.Parser()); err != nil {
			return Loaded{}, fmt.Errorf("config file %s: %w", path, err)
		}
		if err := k.Merge(inFile); err != nil {
			return Loaded{}, fmt.Errorf("config file %s: %w", path, err)
		}
	}
	variables := map[string]string{} // by the key each one sets
	envProvider := env.Provider(".", env.Opt{
		Prefix: envPrefix,
		TransformFunc: func(name, v string) (string, any) {
			key := envKey(name)
			variables[key] = name
			return key, v
		},
		EnvironFunc: func() []string { return environ },
	})
	if err := k.Load(envProvider, nil); err != nil {
		return Loaded{}, fmt.Errorf("environment: %w", err)
	}

	var c Config
	var decoded mapstructure.Metadata
	if err := k.UnmarshalWithConf("", &c, koanf.UnmarshalConf{DecoderConfig: &mapstructure.DecoderConfig{
		// A variable gives a list of texts separated by commas.
		DecodeHook: mapstructure.ComposeDecodeHookFunc(
			mapstructure.StringToTimeDurationHookFunc(), mapstructure.StringToSliceHookFunc(",")),
		WeaklyTypedInput: true, TagName: "koanf", Result: &c, Metadata: &decoded,
	}}); err != nil {
		return Loaded{}, fmt.Errorf("decode: %w", err)
	}
	if err := c.Validate(); err != nil {
		return Loaded{}, err
	}
	return Loaded{
		Config:  c,
		sources: sources(inFile.Keys(), variables),
		ignored: ignored(decoded.Unused, inFile.Keys(), variables),
	}, nil
}

// envKey maps RECON_DATABASE__URL to database.url. A single underscore stays
// part of the key, so RECON_PUBLIC_URL is public_url.
func envKey(k string) string {
	k = strings.ToLower(strings.TrimPrefix(k, envPrefix))
	return strings.ReplaceAll(k, "__", ".")
}
