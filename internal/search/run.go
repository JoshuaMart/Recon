package search

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Views.
const (
	ViewServices = "services"
	ViewHosts    = "hosts"
	ViewAssets   = "assets"
)

// Request is a search.
type Request struct {
	Query  string
	View   string
	Cursor string
	Limit  int
	Now    time.Time
}

// Page is a page of results and the cursor of the next one.
type Page struct {
	Query string `json:"query"`
	View  string `json:"view"`
	Rows  []Row  `json:"rows"`
	Next  string `json:"next,omitempty"`
	Limit int    `json:"limit"`
}

// Querier runs a query: a pool or a transaction.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// prepare parses and compiles, and adds the view's narrowing. It fills in the
// default view, and refuses one it does not know.
func prepare(req *Request) (Node, Compiled, error) {
	switch req.View {
	case "":
		req.View = ViewServices
	case ViewServices, ViewHosts, ViewAssets:
	default:
		return nil, Compiled{}, &QueryError{Kind: "bad_value", Field: "view", Detail: "view is services, hosts or assets"}
	}
	n, err := Parse(req.Query)
	if err != nil {
		return nil, Compiled{}, err
	}
	c, err := Compile(n, req.Now)
	if err != nil {
		return nil, Compiled{}, err
	}
	if req.View == ViewServices && (n == nil || !MentionsKind(n)) {
		c.Where = "(" + c.Where + ") AND ac.kind IN ('service', 'url')"
	}
	return n, c, nil
}

// checked is prepare, with the expressions read by PostgreSQL too.
func checked(ctx context.Context, db Querier, req *Request) (Node, Compiled, error) {
	n, c, err := prepare(req)
	if err != nil {
		return nil, Compiled{}, err
	}
	return n, c, checkRegexes(ctx, db, n)
}

// text is the canonical form of a query, empty for everything.
func text(n Node) string {
	if n == nil {
		return ""
	}
	return n.String()
}

// pageLimit bounds how many rows a page holds.
func pageLimit(asked int) int { return min(max(asked, 1), 500) }

// Validate parses and compiles a request without running it, so a refusal can
// be answered before a streamed body starts or a search is saved.
func Validate(ctx context.Context, db Querier, req Request) error {
	_, _, err := checked(ctx, db, &req)
	return err
}

// Search runs one page, newest first.
func Search(ctx context.Context, pool *pgxpool.Pool, req Request) (Page, error) {
	req.Limit = pageLimit(req.Limit)
	n, c, err := checked(ctx, pool, &req)
	if err != nil {
		return Page{}, err
	}
	page := Page{Query: text(n), View: req.View, Limit: req.Limit, Rows: []Row{}}

	after := ""
	if req.Cursor != "" {
		t, id, err := decodeCursor(req.View, req.Cursor, uuid.Parse)
		if err != nil {
			return Page{}, err
		}
		after = " AND (ac.first_seen, ac.asset_id) < (" + c.Args.Bind(t) + ", " + c.Args.Bind(id) + ")"
	}
	order := " ORDER BY ac.first_seen DESC, ac.asset_id DESC LIMIT " + c.Args.Bind(req.Limit+1)

	sql := `SELECT ` + selectRow + `, NULL::text[] FROM ` + From + ` WHERE ` + c.Where + after + order
	if req.View == ViewHosts {
		// The hosts of the matching assets, each with its matching services.
		sql = `WITH m AS (SELECT ac.program_id, ac.host, ac.kind, ac.key FROM ` + From + ` WHERE ` + c.Where + `)
SELECT ` + selectRow + `,
  (SELECT array_agg(m2.key ORDER BY m2.key) FROM m m2 WHERE m2.program_id = ac.program_id AND m2.host = ac.host AND m2.kind IN ('service', 'url'))
FROM ` + From + `
WHERE ac.kind IN ('fqdn', 'ip') AND EXISTS (SELECT 1 FROM m WHERE m.program_id = ac.program_id AND m.host = ac.host)` + after + order
	}
	rows, err := pool.Query(ctx, sql, c.Args...)
	if err != nil {
		return Page{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var services []string
		r, err := scanRow(rows, &services)
		if err != nil {
			return Page{}, err
		}
		r.Services = services
		page.Rows = append(page.Rows, r)
	}
	if err := rows.Err(); err != nil {
		return Page{}, err
	}
	// One more row than asked was read: it says that a next page exists.
	if len(page.Rows) > req.Limit {
		page.Rows = page.Rows[:req.Limit]
		last := page.Rows[req.Limit-1]
		page.Next = encodeCursor(req.View, last.FirstSeen, last.AssetID.String())
	}
	return page, nil
}
