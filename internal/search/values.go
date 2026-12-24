package search

import (
	"cmp"
	"math"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const maxRegex = 200

// text is equality without case, a glob with *, or a regex.
func (c *compiler) text(col, field string, v Value) (string, error) {
	switch {
	case v.Op != "" || v.To != "":
		return "", c.bad(field, "a text field takes no comparison or range")
	case v.Regex:
		if len(v.Lit) > maxRegex {
			return "", c.bad(field, "a regex longer than %d characters", maxRegex)
		}
		if _, err := regexp.Compile(v.Lit); err != nil {
			return "", c.bad(field, "bad regex: %v", err)
		}
		return col + " ~* " + c.arg(v.Lit), nil
	case strings.Contains(v.Lit, "*"):
		return col + " ILIKE " + c.arg(likeGlob(v.Lit)) + ` ESCAPE '\'`, nil
	}
	return "lower(" + col + ") = lower(" + c.arg(v.Lit) + ")", nil
}

// likeGlob turns a * glob into a LIKE pattern, escaping LIKE's own wildcards.
func likeGlob(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`, `*`, `%`)
	return r.Replace(s)
}

func (c *compiler) domain(col, field string, v Value) (string, error) {
	if v.Op != "" || v.To != "" || v.Regex || strings.Contains(v.Lit, "*") {
		return "", c.bad(field, "takes a domain, without wildcard")
	}
	d := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(v.Lit)), ".")
	// Label boundaries: target.com matches a.target.com, never eviltarget.com.
	return "(" + col + " = " + c.arg(d) + " OR " + col + " LIKE " + c.arg("%."+likeGlob(d)) + ` ESCAPE '\')`, nil
}

var scopeValues = map[string]string{
	"in": "in_scope", "out": "out_of_scope", "unknown": "unknown",
	"in_scope": "in_scope", "out_of_scope": "out_of_scope",
}

func (c *compiler) enum(f Field, t Term) (string, error) {
	var vals []string
	for _, v := range t.Values {
		if v.Op != "" || v.To != "" || v.Regex {
			return "", c.bad(t.Field, "takes values of %v", f.Values)
		}
		lit := strings.ToLower(v.Lit)
		if t.Field == "scope" {
			mapped, ok := scopeValues[lit]
			if !ok {
				return "", c.bad(t.Field, "%q is not one of in, out, unknown", v.Lit)
			}
			vals = append(vals, mapped)
			continue
		}
		if !slices.Contains(f.Values, lit) {
			return "", c.bad(t.Field, "%q is not one of %v", v.Lit, f.Values)
		}
		vals = append(vals, lit)
	}
	return f.column + " = ANY(" + c.arg(vals) + "::text[])", nil
}

func (c *compiler) number(f Field, v Value) (string, error) {
	if v.Regex {
		return "", c.bad(f.Name, "a number takes no regex")
	}
	if f.Kind == KStatus && v.Op == "" && v.To == "" && len(v.Lit) == 3 && strings.HasSuffix(strings.ToLower(v.Lit), "xx") {
		// Any digit: targets answer 999 too, and the facet gives its class.
		d, err := strconv.Atoi(v.Lit[:1])
		if err != nil {
			return "", c.bad(f.Name, "%q is not a status class", v.Lit)
		}
		return f.column + " BETWEEN " + c.arg(d*100) + " AND " + c.arg(d*100+99), nil
	}
	lo, err := c.integer(f, v.Lit)
	if err != nil {
		return "", err
	}
	if v.To != "" {
		hi, err := c.integer(f, v.To)
		if err != nil {
			return "", err
		}
		return f.column + " BETWEEN " + c.arg(lo) + " AND " + c.arg(hi), nil
	}
	return f.column + " " + cmp.Or(v.Op, "=") + " " + c.arg(lo), nil
}

// integer reads a number its column can hold: past it, PostgreSQL refuses the
// parameter, which would read as a fault of ours.
func (c *compiler) integer(f Field, lit string) (int, error) {
	n, err := strconv.Atoi(lit)
	if err != nil {
		return 0, c.bad(f.Name, "%q is not a number", lit)
	}
	limit := math.MaxInt32
	if f.Name == "asn" {
		limit = math.MaxUint32
	}
	if n > limit || n < -limit {
		return 0, c.bad(f.Name, "%s is out of range", lit)
	}
	return n, nil
}

func (c *compiler) ip(col, field string, v Value) (string, error) {
	if v.Op != "" || v.To != "" || v.Regex {
		return "", c.bad(field, "takes an address or a network")
	}
	p, err := netip.ParsePrefix(v.Lit)
	if err != nil {
		a, aerr := netip.ParseAddr(v.Lit)
		if aerr != nil {
			return "", c.bad(field, "%q is not an address or a network", v.Lit)
		}
		p = netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen())
	}
	return "EXISTS (SELECT 1 FROM unnest(" + col + ") i WHERE i <<= " + c.arg(p.Masked().String()) + "::inet)", nil
}

// age reads 30m, 24h, 7d, 4w. Past 292 years, what a duration holds, it is not
// one.
func age(s string) (time.Duration, bool) {
	if len(s) < 2 {
		return 0, false
	}
	unit := map[byte]time.Duration{'m': time.Minute, 'h': time.Hour, 'd': 24 * time.Hour, 'w': 7 * 24 * time.Hour}[s[len(s)-1]]
	n, err := strconv.ParseInt(s[:len(s)-1], 10, 64)
	if unit == 0 || err != nil || n < 0 || n > int64(math.MaxInt64/unit) {
		return 0, false
	}
	return time.Duration(n) * unit, true
}

func (c *compiler) date(col, field string, v Value) (string, error) {
	if v.Regex || v.To != "" {
		return "", c.bad(field, "takes a date or an age, with an optional comparison")
	}
	if d, ok := age(v.Lit); ok {
		// An age is how long ago: <7d is newer than seven days ago.
		at := c.arg(c.now.Add(-d))
		switch v.Op {
		case "", "<":
			return col + " > " + at, nil
		case "<=":
			return col + " >= " + at, nil
		case ">":
			return col + " < " + at, nil
		case ">=":
			return col + " <= " + at, nil
		}
	}
	t, err := time.Parse(time.DateOnly, v.Lit)
	if err != nil {
		if t, err = time.Parse(time.RFC3339, v.Lit); err != nil {
			return "", c.bad(field, "%q is not a date (2026-10-01) or an age (7d)", v.Lit)
		}
	}
	if v.Op == "" {
		return "(" + col + " >= " + c.arg(t) + " AND " + col + " < " + c.arg(t.Add(24*time.Hour)) + ")", nil
	}
	return col + " " + v.Op + " " + c.arg(t), nil
}
