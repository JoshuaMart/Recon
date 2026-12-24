package ingest

import (
	"strings"
	"testing"
)

func TestDropNUL(t *testing.T) {
	for in, want := range map[string]string{
		`{"title":"A\u0000PI\u0000"}`:    `{"title":"API"}`,
		`{"title":"a \\u0000 b"}`:        `{"title":"a \\u0000 b"}`,
		`{"title":"a \\\u0000 b"}`:       `{"title":"a \\ b"}`,
		`{"title":"\u00e9 \"q\" \n"}`:    `{"title":"\u00e9 \"q\" \n"}`,
		`{"title":"\u0000\u0000\u0000"}`: `{"title":""}`,
	} {
		if got := string(dropNUL([]byte(in))); got != want {
			t.Errorf("dropNUL(%s) = %s, want %s", in, got, want)
		}
	}
}

// A major this version was not written for may mean anything: refused, where a
// minor with fields it ignores is taken.
func TestParseRefusesAnotherMajor(t *testing.T) {
	for in, want := range map[string]string{
		`{"schema_version":"1.9","new_field":{}}`: "",
		`{"schema_version":"2.0"}`:                `schema_version "2.0" is not 1.x`,
		`{"schema_version":"10.0"}`:               `schema_version "10.0" is not 1.x`,
		`{"hosts":[]}`:                            `schema_version "" is not 1.x`,
		`<html>`:                                  "report: invalid character",
	} {
		_, err := Parse([]byte(in))
		if want == "" && err != nil {
			t.Errorf("Parse(%s) = %v", in, err)
		}
		if want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("Parse(%s) = %v, want %q", in, err, want)
		}
	}
}
