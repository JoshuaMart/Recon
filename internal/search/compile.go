package search

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

// From is what a compiled query selects from. The compiler only emits the
// WHERE condition over these aliases.
const From = `asset_current ac
JOIN program p ON p.id = ac.program_id
JOIN asset a ON a.id = ac.asset_id
LEFT JOIN triage tr ON tr.asset_id = ac.asset_id`

// QueryError is a query that parses and asks for something the language does
// not have.
type QueryError struct {
	Kind    string // unknown_field, bad_value
	Field   string
	Detail  string
	Suggest string
}

func (e *QueryError) Error() string { return e.Detail }

// Compiled is a condition and its bind parameters.
type Compiled struct {
	Where string
	Args  Args
}

// Args are the bind parameters of a query, numbered from $1.
type Args []any

// Bind adds a parameter and returns what stands for it in the SQL text. Build
// the text before the call that passes both: Go does not say which of the two
// arguments it reads first.
func (a *Args) Bind(v any) string {
	*a = append(*a, v)
	return "$" + strconv.Itoa(len(*a))
}

// Compile turns a tree into a parameterized condition. A nil tree is TRUE.
// Every value is a bind parameter: nothing from the query reaches the SQL
// text but field names, which come from the registry.
func Compile(n Node, now time.Time) (Compiled, error) { return compile(n, now, false) }

func compile(n Node, now time.Time, feed bool) (Compiled, error) {
	c := &compiler{now: now, feed: feed}
	if n == nil {
		return Compiled{Where: "TRUE"}, nil
	}
	w, err := c.node(n)
	if err != nil {
		return Compiled{}, err
	}
	return Compiled{Where: w, Args: c.args}, nil
}

// MentionsKind reports whether a query asks for kinds itself, in which case a
// view does not narrow it. Only a kind asked for counts: -kind:url in the
// services view means services without the URLs, not everything else.
func MentionsKind(n Node) bool { return asksKind(n, true) }

func asksKind(n Node, positive bool) bool {
	switch v := n.(type) {
	case And:
		return asksKind(v.Left, positive) || asksKind(v.Right, positive)
	case Or:
		return asksKind(v.Left, positive) || asksKind(v.Right, positive)
	case Not:
		return asksKind(v.Node, !positive)
	case Term:
		return positive && v.Field == "kind"
	}
	return false
}

type compiler struct {
	now  time.Time
	args Args
	// feed allows change:, which reads the change a feed row is.
	feed bool
}

func (c *compiler) arg(v any) string { return c.args.Bind(v) }

func (c *compiler) node(n Node) (string, error) {
	switch v := n.(type) {
	case And:
		return c.pair(v.Left, "AND", v.Right)
	case Or:
		return c.pair(v.Left, "OR", v.Right)
	case Not:
		inner, err := c.node(v.Node)
		return "NOT " + inner, err
	case Has:
		cond, ok := hasFields[v.Field]
		if !ok {
			return "", &QueryError{
				Kind: "unknown_field", Field: "has:" + v.Field, Detail: fmt.Sprintf("has: does not know %q", v.Field),
				Suggest: suggest(v.Field, slices.Sorted(maps.Keys(hasFields))),
			}
		}
		return "COALESCE((" + cond + "), false)", nil
	case Term:
		cond, err := c.term(v)
		// A term is false, never unknown, so NOT keeps what has no value.
		return "COALESCE((" + cond + "), false)", err
	}
	return "", fmt.Errorf("search: unknown node %T", n)
}

func (c *compiler) pair(left Node, op string, right Node) (string, error) {
	l, err := c.node(left)
	if err != nil {
		return "", err
	}
	r, err := c.node(right)
	return "(" + l + " " + op + " " + r + ")", err
}

func (c *compiler) term(t Term) (string, error) {
	if name, ok := strings.CutPrefix(t.Field, "header."); ok && name != "" {
		return c.anyOf(t.Values, func(v Value) (string, error) {
			return c.text("ac.headers ->> "+c.arg(name), t.Field, v)
		})
	}
	if t.Field == changeField.Name {
		if !c.feed {
			return "", &QueryError{Kind: "unknown_field", Field: t.Field, Detail: "change: filters the changes feed only"}
		}
		return c.enum(changeField, t)
	}
	f, ok := fields[t.Field]
	if !ok {
		return "", &QueryError{
			Kind: "unknown_field", Field: t.Field, Detail: fmt.Sprintf("unknown field %q", t.Field),
			Suggest: suggest(t.Field, slices.Sorted(maps.Keys(fields))),
		}
	}
	switch f.Kind {
	case KEnum:
		return c.enum(f, t)
	case KTech:
		return c.tech(t)
	}
	return c.anyOf(t.Values, func(v Value) (string, error) { return c.value(f, v) })
}

// value is the condition of one value, for the kinds that take them one by one.
func (c *compiler) value(f Field, v Value) (string, error) {
	switch f.Kind {
	case KText:
		if f.Name == "program" {
			return c.program(v)
		}
		return c.text(f.column, f.Name, v)
	case KDomain:
		return c.domain(f.column, f.Name, v)
	case KNumber, KStatus:
		return c.number(f, v)
	case KIP:
		return c.ip(f.column, f.Name, v)
	case KArray, KHeader:
		m, err := c.text("e", f.Name, v)
		return "EXISTS (SELECT 1 FROM unnest(" + f.column + ") e WHERE " + m + ")", err
	case KDate:
		return c.date(f.column, f.Name, v)
	case KCategory:
		m, err := c.text("tc.category", f.Name, v)
		return "EXISTS (SELECT 1 FROM asset_tech tc WHERE tc.asset_id = ac.asset_id AND " + m + ")", err
	}
	return "", fmt.Errorf("search: field %q has no compiler", f.Name)
}

// program matches the name, which a facet gives, or the slug.
func (c *compiler) program(v Value) (string, error) {
	name, err := c.text("p.name", "program", v)
	if err != nil {
		return "", err
	}
	slug, err := c.text("p.slug", "program", v)
	return "(" + name + " OR " + slug + ")", err
}

func (c *compiler) bad(field, format string, a ...any) error {
	return &QueryError{Kind: "bad_value", Field: field, Detail: field + ": " + fmt.Sprintf(format, a...)}
}

// anyOf ORs the conditions of a list of values.
func (c *compiler) anyOf(vs []Value, one func(Value) (string, error)) (string, error) {
	parts := make([]string, 0, len(vs))
	for _, v := range vs {
		p, err := one(v)
		if err != nil {
			return "", err
		}
		parts = append(parts, p)
	}
	if len(parts) == 1 {
		return parts[0], nil
	}
	return "(" + strings.Join(parts, " OR ") + ")", nil
}
