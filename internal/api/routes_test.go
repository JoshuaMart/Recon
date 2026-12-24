package api

import (
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// route is one line of the table in Handler.
type route struct {
	method, path string
	// job is a route a remote job calls, with a token of its run.
	job bool
}

var pattern = regexp.MustCompile(`^(?:([A-Z]+) )?(/.*)$`)

// routes reads the table from its source, so that a test over every route
// cannot forget a new one.
func routes(t *testing.T) []route {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), "server.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var out []route
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) != 2 {
			return true
		}
		lit, ok := call.Args[0].(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		s, err := strconv.Unquote(lit.Value)
		if err != nil {
			t.Fatal(err)
		}
		if m := pattern.FindStringSubmatch(s); m != nil {
			// A pattern without a method takes them all: GET is one.
			r := route{method: m[1], path: m[2], job: strings.HasPrefix(m[2], "/runs/")}
			if r.method == "" {
				r.method = "GET"
			}
			out = append(out, r)
		}
		return true
	})
	if len(out) < 30 {
		t.Fatalf("%d routes read from server.go: the table moved", len(out))
	}
	return out
}
