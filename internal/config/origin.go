package config

import (
	"cmp"
	"slices"
	"strings"
)

// Where a value comes from. A setting neither names holds its default.
const (
	fromFile        = "file"
	fromEnvironment = "environment"
)

// Loaded is the configuration in effect and where it comes from.
type Loaded struct {
	Config
	sources map[string]string
	ignored []Ignored
}

// Ignored is a name that is no setting, so most often a misspelled one. It is
// given as it was written, and never with its value.
type Ignored struct {
	Name   string `json:"name"`
	Source string `json:"source"`
}

// Page is what the settings page shows: the values in effect and the defaults,
// both without the secrets, the source of each value that was given one, and
// the names nothing reads.
func (l Loaded) Page() map[string]any {
	return map[string]any{
		"config":   l.Public(),
		"defaults": Defaults().Public(),
		"sources":  l.sources,
		"ignored":  l.ignored,
	}
}

// sources gives the last place that sets each key: the environment wins.
func sources(inFile []string, variables map[string]string) map[string]string {
	out := map[string]string{}
	for _, key := range inFile {
		out[key] = fromFile
	}
	for key := range variables {
		out[key] = fromEnvironment
	}
	return out
}

// ignored names what the decoding left unused, as the owner wrote it. A whole
// section comes as one unused key: each name under it is given.
func ignored(unused, inFile []string, variables map[string]string) []Ignored {
	out := []Ignored{}
	for _, u := range unused {
		if strings.Contains(u, "[") { // inside a list, which only the file holds
			out = append(out, Ignored{u, fromFile})
			continue
		}
		under := func(key string) bool { return key == u || strings.HasPrefix(key, u+".") }
		for _, key := range inFile {
			if under(key) {
				out = append(out, Ignored{key, fromFile})
			}
		}
		for key, name := range variables {
			if under(key) {
				out = append(out, Ignored{name, fromEnvironment})
			}
		}
	}
	slices.SortFunc(out, func(a, b Ignored) int {
		return cmp.Or(cmp.Compare(a.Source, b.Source), cmp.Compare(a.Name, b.Name))
	})
	return out
}
