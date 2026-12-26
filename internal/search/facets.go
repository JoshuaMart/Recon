package search

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Count is one facet value.
type Count struct {
	Value string `json:"value"`
	Count int    `json:"count"`
	// Term is what clicking it adds to the query.
	Term string `json:"term"`
}

// facets are computed over the matching rows: a column expression, the field a
// value turns into, and the table it needs.
var facets = []struct {
	name, expr, term, join string
}{
	{"technologies", "t.name", "tech", "JOIN asset_tech t ON t.asset_id = m.asset_id"},
	{"page_status", "(ac.page_status / 100)::text || 'xx'", "page_status", ""},
	{"ports", "ac.port::text", "port", ""},
	{"programs", "p.name", "program", ""},
	{"cdn", "ac.cdn", "cdn", ""},
	{"state", "ac.lifecycle", "state", ""},
	{"triage", "COALESCE(tr.state, 'new')", "triage", ""},
}

// Facets counts the matching rows per value of each facet, the 20 most
// frequent of each, in one query: the filter is evaluated once, into a
// materialized set every facet counts over.
func Facets(ctx context.Context, pool *pgxpool.Pool, req Request) (map[string][]Count, error) {
	_, c, err := checked(ctx, pool, &req)
	if err != nil {
		return nil, err
	}
	parts := make([]string, 0, len(facets))
	for i, f := range facets {
		parts = append(parts, fmt.Sprintf(`SELECT %d AS f, %s AS v, count(DISTINCT m.asset_id) AS n FROM m
JOIN asset_current ac ON ac.asset_id = m.asset_id
JOIN program p ON p.id = ac.program_id
LEFT JOIN triage tr ON tr.asset_id = m.asset_id %s
WHERE %s IS NOT NULL GROUP BY 2`, i, f.expr, f.join, f.expr))
	}
	sql := `WITH m AS MATERIALIZED (SELECT ac.asset_id FROM ` + From + ` WHERE ` + c.Where + `),
counts AS (` + strings.Join(parts, "\nUNION ALL\n") + `)
SELECT f, v, n FROM (
  SELECT f, v, n, row_number() OVER (PARTITION BY f ORDER BY n DESC, v) AS rank FROM counts
) ranked WHERE rank <= 20 ORDER BY f, n DESC, v`
	rows, err := pool.Query(ctx, sql, c.Args...)
	if err != nil {
		return nil, fmt.Errorf("facets: %w", err)
	}
	defer rows.Close()
	out := map[string][]Count{}
	for _, f := range facets {
		out[f.name] = []Count{}
	}
	for rows.Next() {
		var i, n int
		var v string
		if err := rows.Scan(&i, &v, &n); err != nil {
			return nil, err
		}
		f := facets[i]
		out[f.name] = append(out[f.name], Count{Value: v, Count: n, Term: Term{Field: f.term, Values: []Value{{Lit: v}}}.String()})
	}
	return out, rows.Err()
}
