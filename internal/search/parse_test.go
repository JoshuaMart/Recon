package search

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

// The text is what is saved, shared and shown: printed back, a query must read as
// the same tree, whatever its values look like.
func TestParsePrintsBack(t *testing.T) {
	for in, want := range map[string]string{
		"tech:nginx@<1.25 status:2xx port:8080,8443 -cdn:cloudflare": "",
		"tech:wordpress@5.0..6.1 program:acme* first_seen:<7d":       "",
		"(status:401 OR status:403) has:favicon -triage:ignored":     "",
		"tech:jquery@?":    "",
		"tech:php@7,8.0":   "",
		"status:400..499":  "",
		"  TITLE:x  HAS:B": "title:x has:b",

		// AND binds tighter than OR, and a negation takes one term.
		"a:1 OR b:2 c:3":                "",
		"a:1 OR (b:2 c:3)":              "a:1 OR b:2 c:3",
		"NOT (a:1 b:2) c:3":             "-(a:1 b:2) c:3",
		"NOT (NOT has:tech)":            "-(-has:tech)",
		"-(-(port:80 OR port:443)) a:1": "-(-(port:80 OR port:443)) a:1",
		"NOTE:x ORDER:y":                "note:x order:y", // words that begin as an operator

		// Quoted, a value that bare would read as something else stays quoted.
		`title:"Sign in"`:          "",
		`title:"<script>"`:         "",
		`title:">x"`:               "",
		`title:"1..2"`:             "",
		`title:"/x/"`:              "",
		`title:""`:                 "",
		`title:"a,b"`:              "",
		`tech:"Vue@next"`:          "",
		`title:"say \"hi\" \\ \o"`: `title:"say \"hi\" \\ o"`,
		`title:"plain"`:            "title:plain",

		// An expression is kept as it is, its escaped slashes with it.
		"host:/^dev[0-9]+\\./":             "",
		`final_url:/\/admin\// status:200`: "",

		// The bounds of a range are read bare, so they print bare.
		`tech:x@5.0"..6`: "",
		"tech:x@1..2..3": "",
		"tech:x@1../2":   "",
	} {
		if want == "" {
			want = in
		}
		n, err := Parse(in)
		if err != nil {
			t.Errorf("Parse(%q): %v", in, err)
			continue
		}
		if got := n.String(); got != want {
			t.Errorf("Parse(%q) prints %q, want %q", in, got, want)
		}
		if again, err := Parse(n.String()); err != nil || !reflect.DeepEqual(again, n) {
			t.Errorf("%q printed %q, which reads as %#v, %v, instead of %#v", in, n.String(), again, err, n)
		}
	}
}

// An error says where the query stops making sense: the interface points there.
func TestParseErrors(t *testing.T) {
	for in, want := range map[string]SyntaxError{
		"nginx":                   {0, `"nginx" is not field:value`},
		":x":                      {0, `"" is not field:value`},
		"port:80 nginx":           {8, `"nginx" is not field:value`},
		"a:":                      {2, "a value is missing"},
		"a:1,":                    {4, "a value is missing"},
		"(a:1":                    {4, "a ) is missing"},
		"a:1 )":                   {4, `unexpected ")"`},
		"a:1 OR":                  {6, "a term is missing"},
		"-":                       {1, "a term is missing"},
		`title:"x`:                {8, "a quote is not closed"},
		"host:/x":                 {5, "a regex is not closed"},
		"has:a,b":                 {0, "has: takes one field"},
		"has:>a":                  {0, "has: takes one field"},
		strings.Repeat("a", 4097): {0, "query longer than 4096 characters"},
		"title:a\x00b":            {0, "the query is not text"}, // PostgreSQL takes neither
		"title:\"\xff\"":          {0, "the query is not text"},
	} {
		n, err := Parse(in)
		if se, ok := errors.AsType[*SyntaxError](err); !ok || *se != want {
			t.Errorf("Parse(%.20q) = %v, %v, want %v", in, n, err, &want)
		}
	}
}

func TestAnEmptyQueryIsEverything(t *testing.T) {
	if n, err := Parse(" \t "); err != nil || n != nil {
		t.Errorf("%v, %v", n, err)
	}
	if c, err := Compile(nil, time.Now()); err != nil || c.Where != "TRUE" {
		t.Errorf("%+v, %v", c, err)
	}
}

// A letter whose encoding holds a byte that is a space in Latin-1 (à, Å) is a
// letter: read byte by byte, it cut the value in two.
func TestAccentedLettersAreNotSpaces(t *testing.T) {
	for in, want := range map[string]string{
		"title:*voilà* status:200":      "title:*voilà* status:200",
		"title:Åre":                     "title:Åre",
		"title:a\u00a0port:80":          "title:a port:80", // a space that does not break is still one
		"title:\"a\u00a0b\"":            "title:\"a\u00a0b\"",
		"title:\"a\nb\"":                "title:\"a\nb\"",
		"(title:x OR\u00a0title:y) a:1": "(title:x OR title:y) a:1",
	} {
		n, err := Parse(in)
		if err != nil {
			t.Errorf("Parse(%q): %v", in, err)
			continue
		}
		if n.String() != want {
			t.Errorf("Parse(%q) prints %q, want %q", in, n.String(), want)
		}
	}
}
