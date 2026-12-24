// Package render dispatches due renders to the Fingerprinter, a few at once and
// politely to each target, and writes what comes back: the fingerprint observation, the
// technologies, the screenshot.
package render

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"math/rand/v2"
	"time"

	"github.com/JoshuaMart/fingerprinter/model"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/JoshuaMart/recon/internal/fingerprint"
	"github.com/JoshuaMart/recon/internal/inventory"
	"github.com/JoshuaMart/recon/internal/store"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// layer is the observation a render writes.
const layer = "fingerprint"

// Settings are the render cadences and the screenshot policy.
type Settings struct {
	Periodic time.Duration // next render after a successful one
	Retry    time.Duration // next render after the target did not answer
	Quality  int           // JPEG quality of stored screenshots
	Keep     int           // distinct screenshots kept per asset
	Jitter   float64
}

// DefaultSettings are the documented defaults.
var DefaultSettings = Settings{Periodic: 21 * 24 * time.Hour, Retry: 6 * time.Hour, Quality: 70, Keep: 3, Jitter: 0.1}

// Writer writes render outcomes.
type Writer struct {
	Store    *store.Store
	Storage  fingerprint.Storage
	Settings Settings
	Now      func() time.Time
	Rand     func() float64
}

func (w *Writer) now() time.Time { return w.Now().UTC().Truncate(time.Microsecond) }

func (w *Writer) after(d time.Duration) time.Time {
	r := w.Rand
	if r == nil {
		r = rand.Float64 //nolint:gosec // jitter
	}
	return w.now().Add(time.Duration(float64(d) * (1 + w.Settings.Jitter*(2*r()-1))))
}

// retryAfter is the wait after this many target failures in a row: Retry,
// doubled each time, never past Periodic. A dead service is not retried
// every few hours forever; verification still sees it come back.
func (w *Writer) retryAfter(failures int) time.Duration {
	d := w.Settings.Retry
	for i := 1; i < failures && d < w.Settings.Periodic; i++ {
		d *= 2
	}
	return min(d, w.Settings.Periodic)
}

// write runs fn in one transaction, with an inventory writer on the target's
// program.
func (w *Writer) write(ctx context.Context, t Target, now time.Time, fn func(q *sqlcgen.Queries, inv *inventory.Writer) error) error {
	return pgx.BeginFunc(ctx, w.Store.Pool, func(tx pgx.Tx) error {
		q := w.Store.Q.WithTx(tx)
		return fn(q, &inventory.Writer{Q: q, ProgramID: t.ProgramID, Now: now, ProgramActive: true})
	})
}

// Shot prepares the screenshot of a render, nil when it carries none. It is
// apart from Result, which holds a transaction: decoding an image takes a while.
func (w *Writer) Shot(r *model.Result) (*fingerprint.Shot, error) {
	if r.Screenshot == nil || *r.Screenshot == "" {
		return nil, nil
	}
	s, err := fingerprint.Prepare(*r.Screenshot, w.Settings.Quality)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

// Result writes a successful render and its screenshot, nil when there is none.
func (w *Writer) Result(ctx context.Context, t Target, r *model.Result, shot *fingerprint.Shot) error {
	now := w.now()
	return w.write(ctx, t, now, func(q *sqlcgen.Queries, inv *inventory.Writer) error {
		cur, err := q.GetAssetCurrent(ctx, t.AssetID)
		if err != nil {
			return err
		}
		data := fingerprint.Normalize(r)
		if err := observe(ctx, q, inv, t.AssetID, data, r.Version); err != nil {
			return err
		}
		// The first successful render is a first sight, not a change: its
		// technologies are stored without a change each.
		if err := technologies(ctx, q, inv, t.AssetID, r.Technologies, cur.LastRenderAt != nil); err != nil {
			return err
		}
		if err := q.SetRenderCurrent(ctx, current(t.AssetID, data, r.Technologies)); err != nil {
			return err
		}
		if err := settle(ctx, inv, t, "ok"); err != nil {
			return err
		}
		// A page without its capture is rendered again soon, backing off like a
		// failure: a loaded renderer drops it when the page takes its whole
		// budget. A redirect has none to give, its target is rendered on its own.
		next, failures := w.after(w.Settings.Periodic), int16(0)
		if shot == nil && !redirect(r) {
			failures = min(cur.RenderFailures, math.MaxInt16-1) + 1
			next = w.after(w.retryAfter(int(failures)))
		}
		if err := q.ScheduleRender(ctx, sqlcgen.ScheduleRenderParams{AssetID: t.AssetID, Next: next, RenderedAt: &now, Failures: failures}); err != nil {
			return err
		}
		if shot == nil {
			return nil
		}
		return w.screenshot(ctx, q, t.AssetID, *shot, now)
	})
}

// Unreachable writes a render where the target did not answer the browser: a
// measurement, which feeds unobservable and never a death.
func (w *Writer) Unreachable(ctx context.Context, t Target, reason string) error {
	return w.write(ctx, t, w.now(), func(q *sqlcgen.Queries, inv *inventory.Writer) error {
		if _, err := inv.Observe(ctx, t.AssetID, layer, "error", map[string]string{"browser": reason}, ""); err != nil {
			return err
		}
		if err := settle(ctx, inv, t, "error"); err != nil {
			return err
		}
		return w.backOff(ctx, q, t)
	})
}

// Postpone puts off a render that keeps failing on the renderer's side, on the
// curve of a failing target. Nothing is observed: the target was not measured.
func (w *Writer) Postpone(ctx context.Context, t Target) error {
	return w.write(ctx, t, w.now(), func(q *sqlcgen.Queries, _ *inventory.Writer) error { return w.backOff(ctx, q, t) })
}

// backOff counts one more failure in a row, and moves the due date by it.
func (w *Writer) backOff(ctx context.Context, q *sqlcgen.Queries, t Target) error {
	failures, err := q.RecordRenderFailure(ctx, t.AssetID)
	if err != nil {
		return err
	}
	return q.SetNextRender(ctx, sqlcgen.SetNextRenderParams{AssetID: t.AssetID, Next: w.after(w.retryAfter(int(failures)))})
}

func settle(ctx context.Context, inv *inventory.Writer, t Target, outcome string) error {
	_, _, err := inv.Settle(ctx, inventory.Settle{ID: t.AssetID, Kind: t.Kind, Outcomes: map[string]string{layer: outcome}, Verify: true})
	return err
}

// observe writes the observation, and one change when the page moved on
// anything but its technologies, which have their own.
func observe(ctx context.Context, q *sqlcgen.Queries, inv *inventory.Writer, id uuid.UUID, data fingerprint.Data, version string) error {
	// Compared with the last page seen: a failed render in between is an
	// observation too, and says nothing of the page.
	before, err := q.LastData(ctx, sqlcgen.LastDataParams{AssetID: id, Layer: layer, Outcome: new("ok")})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if _, err := inv.Observe(ctx, id, layer, "ok", data, version); err != nil {
		return err
	}
	if before == nil {
		return nil
	}
	moved, err := otherThanTech(before, data)
	if err != nil || !moved {
		return err
	}
	return inv.Change(ctx, id, "render_changed", layer, json.RawMessage(before), data)
}

// redirect says whether the render ended on a redirect, which has no page of
// the target: an HTTP one, or the page sending the browser to another host.
func redirect(r *model.Result) bool {
	if r.ExternalRedirect != "" {
		return true
	}
	if len(r.Chain) == 0 {
		return false
	}
	c := r.Chain[len(r.Chain)-1].StatusCode
	return c >= 300 && c < 400
}

// otherThanTech reports whether two fingerprint observations differ in
// anything but their technologies, which have their own changes.
func otherThanTech(before json.RawMessage, after fingerprint.Data) (bool, error) {
	var b fingerprint.Data
	if err := json.Unmarshal(before, &b); err != nil {
		return false, err
	}
	b.Technologies, after.Technologies = nil, nil
	bj, err := json.Marshal(b)
	if err != nil {
		return false, err
	}
	aj, err := json.Marshal(after)
	if err != nil {
		return false, err
	}
	return string(bj) != string(aj), nil
}
