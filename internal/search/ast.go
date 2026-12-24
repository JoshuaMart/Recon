package search

import (
	"strings"
	"unicode"
)

// Node is a query tree. String prints it back as text, canonical form.
type Node interface {
	String() string
}

// And is two nodes that both hold.
type And struct{ Left, Right Node }

// Or is two nodes of which one holds.
type Or struct{ Left, Right Node }

// Not negates a node.
type Not struct{ Node Node }

// Has is has:field.
type Has struct{ Field string }

// Term is field:values, OR between the values.
type Term struct {
	Field  string
	Values []Value
	// Versions is the @ constraint of a tech term, OR between them. Nil means
	// no constraint, NoVersion means @?.
	Versions  []Value
	NoVersion bool
}

// Value is one value of a term.
type Value struct {
	Op    string // "", ">", ">=", "<", "<="
	Lit   string
	To    string // set for a range a..b
	Regex bool
}

func (n And) String() string { return group(n.Left, false) + " " + group(n.Right, false) }
func (n Or) String() string  { return n.Left.String() + " OR " + n.Right.String() }
func (n Not) String() string { return "-" + group(n.Node, true) }
func (n Has) String() string { return "has:" + n.Field }

// group parenthesizes what would bind differently printed bare: an OR inside
// an AND, and anything composite under a NOT.
func group(n Node, underNot bool) string {
	switch n.(type) {
	case Or:
		return "(" + n.String() + ")"
	case And, Not:
		if underNot {
			return "(" + n.String() + ")"
		}
	}
	return n.String()
}

func (t Term) String() string {
	var b strings.Builder
	b.WriteString(t.Field)
	b.WriteByte(':')
	for i, v := range t.Values {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(v.String())
	}
	if t.NoVersion {
		b.WriteString("@?")
	}
	for i, v := range t.Versions {
		if i == 0 {
			b.WriteByte('@')
		} else {
			b.WriteByte(',')
		}
		b.WriteString(v.String())
	}
	return b.String()
}

func (v Value) String() string {
	switch {
	case v.Regex:
		return "/" + v.Lit + "/"
	case v.To != "":
		// Bounds are read bare, so they print bare.
		return v.Lit + ".." + v.To
	}
	return v.Op + Quote(v.Lit)
}

// Quote prints a literal as the language reads it back: in quotes when bare it
// would end early or read as something else, a comparison, a regex, a range.
func Quote(s string) string {
	if s == "" || strings.ContainsFunc(s, unicode.IsSpace) || strings.ContainsAny(s, `,()"@`) || strings.Contains(s, "..") ||
		strings.HasPrefix(s, "<") || strings.HasPrefix(s, ">") || strings.HasPrefix(s, "/") {
		return `"` + strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), `"`, `\"`) + `"`
	}
	return s
}
