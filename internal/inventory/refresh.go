package inventory

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JoshuaMart/recon/internal/scope"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// Rules loads the rules in force for a program as a classifier.
func Rules(ctx context.Context, q *sqlcgen.Queries, programID uuid.UUID) (*scope.Classifier, []scope.Rule, error) {
	rows, err := q.ListOpenRules(ctx, programID)
	if err != nil {
		return nil, nil, err
	}
	rules := make([]scope.Rule, 0, len(rows))
	for _, r := range rows {
		rules = append(rules, scope.Rule{Kind: r.Kind, Matcher: r.Matcher, Pattern: r.Pattern})
	}
	return scope.NewClassifier(rules), rules, nil
}

// Refreshed is what a refresh changed.
type Refreshed struct {
	Declared     int `json:"declared"`
	Reclassified int `json:"reclassified"`
	AutoScans    int `json:"auto_scans"`
}

// Refresh brings a program's inventory in line with its rules, in the
// transaction that wrote them: what an include rule names is declared, every
// asset is classified again, and a wildcard created now is queued for recon
// when auto-scan says so.
func Refresh(ctx context.Context, q *sqlcgen.Queries, p sqlcgen.Program, defaultAutoScan string, now time.Time) (Refreshed, error) {
	c, rules, err := Rules(ctx, q, p.ID)
	if err != nil {
		return Refreshed{}, err
	}
	w := &Writer{Q: q, ProgramID: p.ID, Classifier: c, Now: now}
	source := "manual"
	if p.Origin == "scopesextractor" {
		source = "scopesextractor"
	}
	var res Refreshed
	for _, r := range rules {
		if r.Kind != scope.Include || (r.Matcher != scope.FQDN && r.Matcher != scope.URLPrefix) {
			continue
		}
		d, err := w.Declare(ctx, r.Pattern, source)
		if err != nil {
			return res, fmt.Errorf("declare %s: %w", r, err)
		}
		// d.Error is a pattern stored before canon refused it: nothing to declare.
		if d.Created {
			res.Declared++
		}
	}

	if res.Reclassified, err = w.reclassify(ctx); err != nil {
		return res, err
	}
	if err := SyncSchedule(ctx, q, p.ID, now); err != nil {
		return res, err
	}

	autoScan := defaultAutoScan
	if p.AutoScan != nil {
		autoScan = *p.AutoScan
	}
	if autoScan == "on_new" && p.State == "active" {
		res.AutoScans, err = scanNewWildcards(ctx, q, p.ID, now)
	}
	return res, err
}

// scanNewWildcards queues a recon for each wildcard created at now, which is
// how this call's are told from the others.
func scanNewWildcards(ctx context.Context, q *sqlcgen.Queries, programID uuid.UUID, now time.Time) (int, error) {
	fresh, err := q.NewWildcards(ctx, sqlcgen.NewWildcardsParams{ProgramID: programID, Now: now})
	if err != nil {
		return 0, err
	}
	n := 0
	for _, id := range fresh {
		_, err := q.EnqueueRun(ctx, sqlcgen.EnqueueRunParams{
			ProgramID: programID, Kind: "recon", Stage: "full", WildcardID: &id, Trigger: "auto_scan", Now: now,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			continue // already queued or running
		}
		if err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// Reclassify gives every asset of a program the status its rules in force give
// it, and its due dates with it, in the caller's transaction.
func Reclassify(ctx context.Context, q *sqlcgen.Queries, programID uuid.UUID, now time.Time) (int, error) {
	c, _, err := Rules(ctx, q, programID)
	if err != nil {
		return 0, err
	}
	n, err := (&Writer{Q: q, ProgramID: programID, Classifier: c, Now: now}).reclassify(ctx)
	if err != nil {
		return n, err
	}
	return n, SyncSchedule(ctx, q, programID, now)
}

func (w *Writer) reclassify(ctx context.Context) (int, error) {
	assets, err := w.Q.ListProgramAssets(ctx, w.ProgramID)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, a := range assets {
		t := scope.Target{Kind: a.Kind, Key: a.Key, Host: a.Host}
		if a.Port != nil {
			t.Port = int(*a.Port)
		}
		status := w.Classifier.Classify(t)
		if status == a.ScopeStatus {
			continue
		}
		if err := w.Q.SetAssetScope(ctx, sqlcgen.SetAssetScopeParams{AssetID: a.ID, ScopeStatus: status}); err != nil {
			return n, err
		}
		if err := w.Change(ctx, a.ID, "scope_changed", "", map[string]any{"scope": a.ScopeStatus}, map[string]any{"scope": status}); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// RefreshAll refreshes every program, each in its own transaction. Run at
// startup, it catches up on rules written while the inventory could not follow,
// such as rules that predate a migration.
func RefreshAll(ctx context.Context, pool *pgxpool.Pool, q *sqlcgen.Queries, now time.Time) (Refreshed, error) {
	programs, err := q.ListPrograms(ctx)
	if err != nil {
		return Refreshed{}, err
	}
	var total Refreshed
	for _, row := range programs {
		err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			tq := q.WithTx(tx)
			p, err := tq.GetProgram(ctx, row.Program.ID)
			if err != nil {
				return err
			}
			// Not a new wildcard: auto-scan reacts to creation, not to a restart.
			r, err := Refresh(ctx, tq, p, "off", now)
			total.Declared += r.Declared
			total.Reclassified += r.Reclassified
			return err
		})
		if err != nil {
			return total, fmt.Errorf("program %s: %w", row.Program.ID, err)
		}
	}
	return total, nil
}
