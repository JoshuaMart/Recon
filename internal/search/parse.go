// Package search is the filter language: a parser from text to an AST that
// prints back to text, a field registry, and a compiler from the AST to
// parameterized SQL over asset_current.
package search

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// SyntaxError points at where the query stopped making sense.
type SyntaxError struct {
	Pos int
	Msg string
}

func (e *SyntaxError) Error() string { return fmt.Sprintf("at %d: %s", e.Pos, e.Msg) }

// maxQuery bounds a query's length: it is typed, not generated.
const maxQuery = 4096

// Parse reads a query. An empty query is nil: everything.
func Parse(q string) (Node, error) {
	if len(q) > maxQuery {
		return nil, &SyntaxError{0, "query longer than 4096 characters"}
	}
	if !utf8.ValidString(q) || strings.Contains(q, "\x00") {
		return nil, &SyntaxError{0, "the query is not text"} // PostgreSQL would refuse it
	}
	p := &parser{src: q}
	p.skip()
	if p.done() {
		return nil, nil
	}
	n, err := p.or()
	if err != nil {
		return nil, err
	}
	p.skip()
	if !p.done() {
		return nil, p.errf("unexpected %q", p.src[p.pos:])
	}
	return n, nil
}

type parser struct {
	src string
	pos int
}

func (p *parser) done() bool { return p.pos >= len(p.src) }

// peek is the byte at the cursor, 0 at the end. Every byte the grammar knows is
// ASCII, so it is never one inside a longer character.
func (p *parser) peek() byte {
	if p.done() {
		return 0
	}
	return p.src[p.pos]
}

// space is the width of the space at the cursor, 0 when there is none. It reads
// a whole character: some letters, à among them, hold a byte that is a space
// when read alone.
func (p *parser) space() int {
	if r, n := utf8.DecodeRuneInString(p.src[p.pos:]); unicode.IsSpace(r) {
		return n
	}
	return 0
}

func (p *parser) skip() {
	for n := p.space(); n > 0; n = p.space() {
		p.pos += n
	}
}

func (p *parser) errf(format string, a ...any) error {
	return &SyntaxError{p.pos, fmt.Sprintf(format, a...)}
}

// keyword reports whether kw (OR, NOT) stands at the cursor as a word.
func (p *parser) keyword(kw string) bool {
	rest, ok := strings.CutPrefix(p.src[p.pos:], kw)
	if !ok {
		return false
	}
	after := parser{src: rest}
	return after.done() || after.space() > 0 || after.peek() == '('
}

func (p *parser) or() (Node, error) {
	left, err := p.and()
	if err != nil {
		return nil, err
	}
	for {
		p.skip()
		if !p.keyword("OR") {
			return left, nil
		}
		p.pos += 2
		right, err := p.and()
		if err != nil {
			return nil, err
		}
		left = Or{left, right}
	}
}

func (p *parser) and() (Node, error) {
	left, err := p.unary()
	if err != nil {
		return nil, err
	}
	for {
		p.skip()
		if p.done() || p.peek() == ')' || p.keyword("OR") {
			return left, nil
		}
		right, err := p.unary()
		if err != nil {
			return nil, err
		}
		left = And{left, right}
	}
}

func (p *parser) unary() (Node, error) {
	p.skip()
	switch {
	case p.peek() == '-':
		p.pos++
		n, err := p.atom()
		return Not{n}, err
	case p.keyword("NOT"):
		p.pos += 3
		n, err := p.atom()
		return Not{n}, err
	}
	return p.atom()
}

func (p *parser) atom() (Node, error) {
	p.skip()
	if p.done() {
		return nil, p.errf("a term is missing")
	}
	if p.peek() == '(' {
		p.pos++
		n, err := p.or()
		if err != nil {
			return nil, err
		}
		p.skip()
		if p.peek() != ')' {
			return nil, p.errf("a ) is missing")
		}
		p.pos++
		return n, nil
	}
	return p.term()
}

func (p *parser) term() (Node, error) {
	start := p.pos
	for !p.done() && p.peek() != ':' && p.space() == 0 && p.peek() != ')' {
		p.pos++
	}
	field := strings.ToLower(p.src[start:p.pos])
	if p.peek() != ':' || field == "" {
		return nil, &SyntaxError{start, fmt.Sprintf("%q is not field:value", p.src[start:p.pos])}
	}
	p.pos++
	if field == "has" {
		vs, err := p.values(false)
		if err != nil {
			return nil, err
		}
		if len(vs) != 1 || vs[0].Op != "" || vs[0].To != "" || vs[0].Regex {
			return nil, &SyntaxError{start, "has: takes one field"}
		}
		return Has{Field: strings.ToLower(vs[0].Lit)}, nil
	}
	t := Term{Field: field}
	vs, err := p.values(field == "tech")
	if err != nil {
		return nil, err
	}
	t.Values = vs
	if field == "tech" && p.peek() == '@' {
		p.pos++
		if p.peek() == '?' {
			p.pos++
			t.NoVersion = true
		} else if t.Versions, err = p.values(false); err != nil {
			return nil, err
		}
	}
	return t, nil
}

// values reads a comma separated list. atStops is set for tech, where @ ends
// the name.
func (p *parser) values(atStops bool) ([]Value, error) {
	var out []Value
	for {
		v, err := p.value(atStops)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
		if p.peek() != ',' {
			return out, nil
		}
		p.pos++
	}
}

func (p *parser) value(atStops bool) (Value, error) {
	if p.peek() == '/' {
		return p.regex()
	}
	var v Value
	for _, op := range []string{">=", "<=", ">", "<"} {
		if strings.HasPrefix(p.src[p.pos:], op) {
			v.Op = op
			p.pos += len(op)
			break
		}
	}
	if p.peek() == '"' {
		lit, err := p.quoted()
		v.Lit = lit
		return v, err
	}
	v.Lit = p.bare(atStops)
	if v.Lit == "" {
		return v, p.errf("a value is missing")
	}
	if v.Op == "" {
		if from, to, ok := strings.Cut(v.Lit, ".."); ok && from != "" && to != "" {
			v.Lit, v.To = from, to
		}
	}
	return v, nil
}

// regex reads /re/. It ends at the first slash not escaped: \/ is a slash
// inside it, which both Go's and PostgreSQL's regex read as a literal slash.
func (p *parser) regex() (Value, error) {
	for i := p.pos + 1; i < len(p.src); i++ {
		switch p.src[i] {
		case '\\':
			i++
		case '/':
			v := Value{Lit: p.src[p.pos+1 : i], Regex: true}
			p.pos = i + 1
			return v, nil
		}
	}
	return Value{}, p.errf("a regex is not closed")
}

// quoted reads a literal in quotes, where a backslash takes what follows it as
// it is.
func (p *parser) quoted() (string, error) {
	var b strings.Builder
	for p.pos++; !p.done(); p.pos++ {
		c := p.peek()
		if c == '"' {
			p.pos++
			return b.String(), nil
		}
		if c == '\\' && p.pos+1 < len(p.src) {
			p.pos++
			c = p.peek()
		}
		b.WriteByte(c)
	}
	return "", p.errf("a quote is not closed")
}

// bare reads a literal up to what ends it.
func (p *parser) bare(atStops bool) string {
	start := p.pos
	for !p.done() && p.space() == 0 {
		if c := p.peek(); c == ',' || c == ')' || c == '(' || (atStops && c == '@') {
			break
		}
		p.pos++
	}
	return p.src[start:p.pos]
}
