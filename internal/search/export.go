package search

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// MaxExport bounds an export.
const MaxExport = 100_000

// Export streams every matching row to fn, up to MaxExport. light skips the
// technologies and thumbnails. Validate comes first: PostgreSQL's refusal of an
// expression is not told apart here.
func Export(ctx context.Context, pool *pgxpool.Pool, req Request, light bool, fn func(Row) error) error {
	_, c, err := prepare(&req)
	if err != nil {
		return err
	}
	cols := selectRow
	if light {
		cols = selectLight
	}
	sql := `SELECT ` + cols + ` FROM ` + From + ` WHERE ` + c.Where +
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
