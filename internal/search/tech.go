package search

import (
	"slices"

	"github.com/JoshuaMart/recon/internal/fingerprint"
)

// tech binds a version to its own technology: the name and the version are
// tested on the same asset_tech row.
func (c *compiler) tech(t Term) (string, error) {
	cond, err := c.anyOf(t.Values, func(v Value) (string, error) { return c.text("t.name", t.Field, v) })
	if err != nil {
		return "", err
	}
	switch {
	case t.NoVersion:
		cond += " AND t.version IS NULL"
	case len(t.Versions) > 0:
		version, err := c.anyOf(t.Versions, c.version)
		if err != nil {
			return "", err
		}
		cond += " AND " + version
	}
	return "EXISTS (SELECT 1 FROM asset_tech t WHERE t.asset_id = ac.asset_id AND " + cond + ")", nil
}

// bounds is the interval a partial version stands for: 1.24 is [1.24, 1.25).
func bounds(s string) (lo, hi []int32, ok bool) {
	lo = fingerprint.ParseVersion(s)
	if lo == nil {
		return nil, nil, false
	}
	hi = slices.Clone(lo)
	hi[len(hi)-1]++
	return lo, hi, true
}

func (c *compiler) version(v Value) (string, error) {
	if v.Regex {
		return "", c.bad("tech", "a version takes no regex")
	}
	lo, hi, ok := bounds(v.Lit)
	if !ok {
		return "", c.bad("tech", "%q is not a version", v.Lit)
	}
	col := "t.version"
	if v.To != "" {
		_, hiTo, ok := bounds(v.To)
		if !ok {
			return "", c.bad("tech", "%q is not a version", v.To)
		}
		return "(" + col + " >= " + c.arg(lo) + "::int[] AND " + col + " < " + c.arg(hiTo) + "::int[])", nil
	}
	switch v.Op {
	case "<":
		return col + " < " + c.arg(lo) + "::int[]", nil
	case "<=":
		return col + " < " + c.arg(hi) + "::int[]", nil
	case ">":
		return col + " >= " + c.arg(hi) + "::int[]", nil
	case ">=":
		return col + " >= " + c.arg(lo) + "::int[]", nil
	}
	return "(" + col + " >= " + c.arg(lo) + "::int[] AND " + col + " < " + c.arg(hi) + "::int[])", nil
}
