package inventory

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JoshuaMart/recon/internal/canon"
	"github.com/JoshuaMart/recon/internal/lifecycle"
	"github.com/JoshuaMart/recon/internal/scope"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// SourceMentioned is the source of a host first read in the certificate or the
// page of another asset.
const SourceMentioned = "mentioned"

// mentionsPerAsset bounds the names taken from one certificate or page. Both
// are written by the target.
const mentionsPerAsset = 200

// DeclareMentions declares the hosts that certificates and pages name under a
// wildcard, and that its program does not know. It returns how many it created.
//
// A name read there is not evidence that anything answers: it starts as a
// candidate, due for a resolve like the host of a rule. Only names in scope are
// kept, since nobody asked for the others.
func DeclareMentions(ctx context.Context, pool *pgxpool.Pool, q *sqlcgen.Queries, now time.Time) (int, error) {
	rows, err := q.MentionedHosts(ctx, mentionsPerAsset)
	if err != nil {
		return 0, err
	}
	var errs []error
	created := map[uuid.UUID]int{}
	classifiers := map[uuid.UUID]*scope.Classifier{}
	for _, m := range rows {
		host, err := canon.FQDN(m.Host)
		if err != nil {
			continue // not a host name: a certificate can hold anything
		}
		m.Host = host
		c := classifiers[m.ProgramID]
		if c == nil {
			if c, _, err = Rules(ctx, q, m.ProgramID); err != nil {
				return 0, err
			}
			classifiers[m.ProgramID] = c
		}
		// An excluded name comes back at each pass, being stored nowhere: it is
		// told here, without a transaction.
		if c.Classify(scope.Target{Kind: KindFQDN, Key: host, Host: host}) != scope.InScope {
			continue
		}
		ok, err := declareMention(ctx, pool, q, m, now)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", host, err))
		}
		if ok {
			created[m.ProgramID]++
		}
	}
	n := 0
	for program, hosts := range created {
		n += hosts
		if _, err := q.FillProgramSchedule(ctx, sqlcgen.FillProgramScheduleParams{
			ID: program, Now: now, JitterSeconds: declaredWithin.Seconds(),
		}); err != nil {
			errs = append(errs, err)
		}
	}
	return n, errors.Join(errs...)
}

// declareMention writes one host in a transaction of its own: several would
// lock rows in another order than a report being taken, which PostgreSQL ends
// by dropping one of the two.
func declareMention(ctx context.Context, pool *pgxpool.Pool, q *sqlcgen.Queries, m sqlcgen.MentionedHostsRow, now time.Time) (created bool, err error) {
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		tq := q.WithTx(tx)
		// Read again with the write: a pause or an exclusion made since the pass
		// began must hold.
		p, err := tq.GetProgram(ctx, m.ProgramID)
		if err != nil || p.State != "active" {
			return err
		}
		c, _, err := Rules(ctx, tq, m.ProgramID)
		if err != nil || c.Classify(scope.Target{Kind: KindFQDN, Key: m.Host, Host: m.Host}) != scope.InScope {
			return err
		}
		w := &Writer{Q: tq, ProgramID: m.ProgramID, Classifier: c, Now: now}
		wr, err := w.Upsert(ctx, Asset{
			Kind: KindFQDN, Key: m.Host, Host: m.Host, Source: SourceMentioned, Lifecycle: lifecycle.Candidate,
			Path: []map[string]any{{"step": "mentioned", "in": m.Place, "of": m.SeenOn}},
		})
		created = wr.New
		return err
	})
	return created && err == nil, err
}
