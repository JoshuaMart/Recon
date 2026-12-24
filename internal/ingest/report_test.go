package ingest

import "testing"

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
