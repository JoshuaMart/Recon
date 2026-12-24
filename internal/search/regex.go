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
	var err error
	eachTerm(n, func(t Term) {
		for _, v := range t.Values {
			if err != nil || !v.Regex {
				continue
			}
			rows, qerr := db.Query(ctx, `SELECT '' ~* $1`, v.Lit)
			if qerr == nil {
				rows.Close()
				qerr = rows.Err()
			}
			var pe *pgconn.PgError
			if errors.As(qerr, &pe) && pe.Code == badRegex {
				qerr = &QueryError{Kind: "bad_value", Field: t.Field, Detail: "PostgreSQL does not read /" + v.Lit + "/: " + pe.Message}
			}
			err = qerr
		}
	})
	return err
}

func eachTerm(n Node, fn func(Term)) {
	switch v := n.(type) {
	case And:
		eachTerm(v.Left, fn)
		eachTerm(v.Right, fn)
	case Or:
		eachTerm(v.Left, fn)
		eachTerm(v.Right, fn)
	case Not:
		eachTerm(v.Node, fn)
	case Term:
		fn(v)
	}
}
