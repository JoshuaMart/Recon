package search

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

// badRegex is PostgreSQL's code for an expression it does not read.
const badRegex = "2201B"

// checkRegexes asks PostgreSQL whether it reads the query's expressions: Go,
// which checks them first, accepts some it does not. Without this the query is
// a fault of the server, and an alert fails at each pass without a word.
func checkRegexes(ctx context.Context, db Querier, n Node) error {
	for _, t := range terms(n) {
		for _, v := range t.Values {
			if !v.Regex {
				continue
			}
			rows, err := db.Query(ctx, `SELECT '' ~* $1`, v.Lit)
			if err == nil {
				rows.Close()
				err = rows.Err()
			}
			if pe, ok := errors.AsType[*pgconn.PgError](err); ok && pe.Code == badRegex {
				return &QueryError{Kind: "bad_value", Field: t.Field, Detail: "PostgreSQL does not read /" + v.Lit + "/: " + pe.Message}
			}
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// terms lists the terms of a query, those of has: left out.
func terms(n Node) []Term {
	switch v := n.(type) {
	case And:
		return append(terms(v.Left), terms(v.Right)...)
	case Or:
		return append(terms(v.Left), terms(v.Right)...)
	case Not:
		return terms(v.Node)
	case Term:
		return []Term{v}
	}
	return nil
}
