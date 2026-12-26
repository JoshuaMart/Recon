package search

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// MaxExport bounds an export.
const MaxExport = 100_000

// ExportOptions is what an export writes of the matching rows.
type ExportOptions struct {
	Light   bool // without the technologies and thumbnails
	NoTwins bool // without the HTTP addresses that HTTPS replaces
}

// Export streams every matching row to fn, up to MaxExport. Validate comes
// first: PostgreSQL's refusal of an expression is not told apart here.
func Export(ctx context.Context, pool *pgxpool.Pool, req Request, opts ExportOptions, fn func(Row) error) error {
	_, c, err := prepare(&req)
	if err != nil {
		return err
	}
	cols := selectRow
	if opts.Light {
		cols = selectLight
	}
	where := c.Where
	if opts.NoTwins {
		where = withoutTwins(where)
	}
	sql := `SELECT ` + cols + ` FROM ` + From + ` WHERE ` + where +
		` ORDER BY ac.first_seen DESC, ac.asset_id DESC LIMIT ` + c.Args.Bind(MaxExport)
	rows, err := pool.Query(ctx, sql, c.Args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		r, err := scanRow(rows)
		if err != nil {
			return err
		}
		if err := fn(r); err != nil {
			return err
		}
	}
	return rows.Err()
}
