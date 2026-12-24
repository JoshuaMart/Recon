package inventory

import (
	"context"
	"math/rand/v2"
	"time"

	"github.com/google/uuid"

	"github.com/JoshuaMart/recon/internal/lifecycle"
	"github.com/JoshuaMart/recon/internal/scope"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// Settle is the end of a pass on one asset: the layers take the outcomes, the
// lifecycle takes the verdict, and a host takes its next due dates.
type Settle struct {
	ID   uuid.UUID
	Kind string
	// Outcomes are this pass's outcomes per layer. Empty for a host the run
	// listed and never reached: nothing is counted, only scheduling moves.
	Outcomes map[string]string
	// Verify is true for a verification run, the only kind allowed to count a
	// failure. A recon only resets and promotes.
	Verify bool
	Stage  string // resolve or full
	// New is set when the pass created the asset, which then needs its first
	// due dates. A recon leaves the dates of an asset it did not move alone:
	// it is verification's to pace.
	New bool
}

// Settle applies one pass. It returns the lifecycle before and after.
func (w *Writer) Settle(ctx context.Context, s Settle) (before, after string, err error) {
	cur, err := w.Q.GetAssetCurrent(ctx, s.ID)
	if err != nil {
		return "", "", err
	}
	layers, okNow, err := w.applyOutcomes(ctx, s)
	if err != nil {
		return "", "", err
	}

	before = cur.Lifecycle
	after = lifecycle.Verdict(s.Kind, before, layers, okNow, w.Now)
	// A recon never moves an asset toward a death: it only brings back what
	// answers.
	revived := after == lifecycle.Active && (before == lifecycle.Candidate || before == lifecycle.Archived)
	if !s.Verify && !revived {
		after = before
	}
	if after != before {
		if err := w.SetLifecycle(ctx, s.ID, after); err != nil {
			return "", "", err
		}
	}
	if s.Kind != KindFQDN || (!s.Verify && !s.New && before == after) {
		return before, after, nil
	}
	archived, err := w.schedule(ctx, s, cur, after, layers)
	if err != nil {
		return "", "", err
	}
	if archived {
		after = lifecycle.Archived
	}
	return before, after, nil
}

// applyOutcomes updates the counters of the layers this pass measured. It
// returns every layer of the asset, and whether one answered ok in this pass.
func (w *Writer) applyOutcomes(ctx context.Context, s Settle) (layers map[string]lifecycle.Layer, okNow bool, err error) {
	rows, err := w.Q.GetLayers(ctx, s.ID)
	if err != nil {
		return nil, false, err
	}
	layers = make(map[string]lifecycle.Layer, len(rows))
	for _, r := range rows {
		layers[r.Layer] = lifecycle.Layer{
			Informative: int(r.InformativeFailures), NonInformative: int(r.NonInformativeFailures),
			FirstFailure: r.FirstFailureAt, LastOK: r.LastOkAt,
		}
	}
	for layer, outcome := range s.Outcomes {
		l := lifecycle.Apply(layers[layer], outcome, w.Now, s.Verify)
		layers[layer] = l
		okNow = okNow || outcome == lifecycle.OK
		if err := w.Q.PutLayer(ctx, sqlcgen.PutLayerParams{
			AssetID: s.ID, Layer: layer,
			InformativeFailures: int32(l.Informative), NonInformativeFailures: int32(l.NonInformative), //nolint:gosec // small counters
			FirstFailureAt: l.FirstFailure, LastOkAt: l.LastOK, Now: w.Now,
		}); err != nil {
			return nil, false, err
		}
	}
	return layers, okNow, nil
}

// schedule writes a host's next due dates. cur is the row before the pass and
// state the lifecycle after it. It reports whether the host was archived, a
// candidate at the end of its curve.
func (w *Writer) schedule(ctx context.Context, s Settle, cur sqlcgen.AssetCurrent, state string, layers map[string]lifecycle.Layer) (archived bool, err error) {
	if cur.ScopeStatus != scope.InScope || !w.ProgramActive {
		return false, w.Q.SetSchedule(ctx, sqlcgen.SetScheduleParams{AssetID: s.ID, CheckedAt: &w.Now})
	}
	if s.Verify && len(s.Outcomes) == 0 && !s.New {
		// Listed and not reached: nothing was measured, but the date of the
		// stage that ran must move, or the host is due again at once.
		resolve, full := w.cadences().Retry(s.Stage, cur.NextResolveAt, cur.NextFullAt, w.Now, w.rand())
		return false, w.Q.SetSchedule(ctx, sqlcgen.SetScheduleParams{
			AssetID: s.ID, NextResolveAt: resolve, NextFullAt: full, BackoffTier: cur.BackoffTier,
		})
	}
	failing := map[string]bool{}
	for name, l := range layers {
		if l.Informative > 0 {
			failing[name] = true
		}
	}
	tier := int(cur.BackoffTier)
	if cur.Lifecycle != state {
		tier = 0
	}
	plan := w.cadences().Schedule(lifecycle.Input{
		State: state, Previous: cur.Lifecycle, Stage: s.Stage, Tier: tier, Failing: failing, FirstSeen: cur.FirstSeen,
		NextResolve: cur.NextResolveAt, NextFull: cur.NextFullAt,
	}, w.Now, w.rand())
	if plan.Archive {
		if err := w.SetLifecycle(ctx, s.ID, lifecycle.Archived); err != nil {
			return false, err
		}
	}
	return plan.Archive, w.Q.SetSchedule(ctx, sqlcgen.SetScheduleParams{
		AssetID: s.ID, NextResolveAt: plan.NextResolve, NextFullAt: plan.NextFull,
		BackoffTier: int32(plan.Tier), CheckedAt: &w.Now, //nolint:gosec // bounded by the curve length
	})
}

// Recheck brings a host's next full forward for a service of its own that is
// failing, and never pushes it back.
func (w *Writer) Recheck(ctx context.Context, hostID uuid.UUID, failures int) error {
	at := w.cadences().Recheck(failures, w.Now, w.rand())
	return w.Q.BringFullForward(ctx, sqlcgen.BringFullForwardParams{AssetID: hostID, At: at})
}

func (w *Writer) cadences() lifecycle.Cadences {
	if w.Cadences == nil {
		return lifecycle.DefaultCadences
	}
	return *w.Cadences
}

func (w *Writer) rand() func() float64 {
	if w.Rand == nil {
		return rand.Float64 //nolint:gosec // jitter, not a secret
	}
	return w.Rand
}

// declaredWithin is the time over which declared hosts get their first resolve.
const declaredWithin = 15 * time.Minute

// SyncSchedule makes a program's due dates follow its scope and state: none
// outside the perimeter or on an inactive program, and a resolve soon for an
// in-scope host that has none.
//
// Render dates follow the same rule, filled within the hour at low priority:
// what comes back in the perimeter is rendered again, without a burst.
func SyncSchedule(ctx context.Context, q *sqlcgen.Queries, programID uuid.UUID, now time.Time) error {
	if _, err := q.ClearProgramSchedule(ctx, programID); err != nil {
		return err
	}
	if _, err := q.FillProgramSchedule(ctx, sqlcgen.FillProgramScheduleParams{ID: programID, Now: now, JitterSeconds: declaredWithin.Seconds()}); err != nil {
		return err
	}
	if _, err := q.ClearRenderSchedule(ctx, programID); err != nil {
		return err
	}
	_, err := q.FillRenderSchedule(ctx, sqlcgen.FillRenderScheduleParams{ID: programID, Now: now, JitterSeconds: time.Hour.Seconds()})
	return err
}
