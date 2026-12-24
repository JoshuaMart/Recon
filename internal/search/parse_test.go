package search

import (
	"errors"
	"testing"
)

func TestParsePrintsBack(t *testing.T) {
	for in, want := range map[string]string{
		"tech:nginx@<1.25 status:2xx port:8080,8443 -cdn:cloudflare": "tech:nginx@<1.25 status:2xx port:8080,8443 -cdn:cloudflare",
		"tech:wordpress@5.0..6.1 program:acme* first_seen:<7d":       "tech:wordpress@5.0..6.1 program:acme* first_seen:<7d",
		"(status:401 OR status:403) has:favicon -triage:ignored":     "(status:401 OR status:403) has:favicon -triage:ignored",
		`title:"Sign in"`:      `title:"Sign in"`,
		"host:/^dev[0-9]+\\./": "host:/^dev[0-9]+\\./",
		"NOT (a:1 b:2)":        "-(a:1 b:2)",
		"a:1 OR b:2 c:3":       "a:1 OR b:2 c:3",
		"tech:jquery@?":        "tech:jquery@?",
		"tech:php@7,8.0":       "tech:php@7,8.0",
		"status:400..499":      "status:400..499",
		"  TITLE:x  ":          "title:x",
	} {
		n, err := Parse(in)
		if err != nil {
			t.Errorf("Parse(%q): %v", in, err)
			continue
		}
		if got := n.String(); got != want {
			t.Errorf("Parse(%q) prints %q, want %q", in, got, want)
		}
		// Printing is the query: parsing it again gives the same text.
		again, err := Parse(n.String())
		if err != nil || again.String() != n.String() {
			t.Errorf("round trip of %q: %v %v", in, again, err)
		}
	}
}

func TestPrecedence(t *testing.T) {
	n, _ := Parse("a:1 OR b:2 c:3")
	or, ok := n.(Or)
	if !ok {
		t.Fatalf("top = %T, want Or: AND binds tighter", n)
	}
	if _, ok := or.Right.(And); !ok {
		t.Errorf("right = %T, want And", or.Right)
	}
}

func TestParseErrors(t *testing.T) {
	for _, in := range []string{"nginx", "a:", "(a:1", "title:\"x", "host:/x", "has:a,b", "a:1 )", ":x"} {
		if n, err := Parse(in); err == nil {
			t.Errorf("Parse(%q) = %v, want an error", in, n)
		}
	}
	if n, err := Parse("   "); err != nil || n != nil {
		t.Errorf("an empty query is everything: %v %v", n, err)
	}
}

// A quoted literal that would read as something else printed bare stays
// quoted, so printing back never changes what a query means.
func TestPrintingBackKeepsMeaning(t *testing.T) {
	for _, in := range []string{`title:"<script>"`, `title:">x"`, `title:"1..2"`, `title:"/x/"`, `host:"a b"`} {
		n, err := Parse(in)
		if err != nil {
			t.Fatalf("Parse(%q): %v", in, err)
		}
		again, err := Parse(n.String())
		if err != nil {
			t.Errorf("%q printed %q, which does not parse: %v", in, n.String(), err)
			continue
		}
		a, b := n.(Term).Values[0], again.(Term).Values[0]
		if a.Lit != b.Lit || a.Op != b.Op || a.To != b.To || a.Regex != b.Regex {
			t.Errorf("%q printed %q, which means %+v instead of %+v", in, n.String(), b, a)
		}
	}
}

func TestANegationOfANegationPrintsBack(t *testing.T) {
	for _, in := range []string{`-(-cdn:*)`, `NOT (NOT has:tech)`, `-(-(port:80 OR port:443))`} {
		n, err := Parse(in)
		if err != nil {
			t.Fatalf("Parse(%q): %v", in, err)
		}
		if again, err := Parse(n.String()); err != nil || again.String() != n.String() {
			t.Errorf("%q printed %q, which reads as %v %v", in, n.String(), again, err)
		}
		if _, ok := n.(Not).Node.(Not); !ok {
			t.Fatalf("%q lost a negation", in)
		}
	}
}

func TestRegexWithAnEscapedSlash(t *testing.T) {
	n, err := Parse(`final_url:/\/admin\// status:200`)
	if err != nil {
		t.Fatal(err)
	}
	v := n.(And).Left.(Term).Values[0]
	if !v.Regex || v.Lit != `\/admin\/` {
		t.Errorf("regex = %+v", v)
	}
	if n.String() != `final_url:/\/admin\// status:200` {
		t.Errorf("prints %q", n.String())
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

// PostgreSQL refuses both in a text: they are the query's fault, not ours.
func TestTextPostgreSQLCannotHoldIsRefused(t *testing.T) {
	for _, in := range []string{"title:a\x00b", "title:\"\xff\""} {
		var se *SyntaxError
		if _, err := Parse(in); !errors.As(err, &se) {
			t.Errorf("Parse(%q) = %v, want a syntax error", in, err)
		}
	}
}

// The bounds of a range are read bare, so they print bare.
func TestRangesPrintBack(t *testing.T) {
	for _, in := range []string{`tech:x@5.0"..6`, "tech:x@1..2..3", "tech:x@1../2"} {
		n, err := Parse(in)
		if err != nil {
			t.Fatalf("Parse(%q): %v", in, err)
		}
		again, err := Parse(n.String())
		if err != nil {
			t.Errorf("%q printed %q, which does not parse: %v", in, n.String(), err)
			continue
		}
		if a, b := n.(Term).Versions[0], again.(Term).Versions[0]; a != b {
			t.Errorf("%q printed %q, which means %+v instead of %+v", in, n.String(), b, a)
		}
	}
}
