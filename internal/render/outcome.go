package render

import (
	"context"
	"errors"

	"github.com/JoshuaMart/fingerprinter/model"

	"github.com/JoshuaMart/recon/internal/fingerprint"
)

// render asks for one render, and acts on how it ended.
func (d *Dispatcher) render(ctx context.Context, t Target) {
	res, err := d.Scanner.Scan(ctx, t.URL())
	switch {
	case errors.Is(err, fingerprint.ErrUnreachable):
		d.forgive(t)
		if err := d.Writer.Unreachable(context.WithoutCancel(ctx), t, fingerprint.Reason(err)); err != nil {
			d.Log.ErrorContext(ctx, "render: writing an unreachable target", "asset", t.AssetID, "err", err)
		}
	case err != nil:
		// Stopping cuts the render short: that is no one's fault.
		if ctx.Err() == nil {
			d.fault(ctx, t, err)
		}
	default:
		d.forgive(t)
		d.write(context.WithoutCancel(ctx), t, res)
	}
}

// fault takes a failure of the renderer: it pauses everything, unless it is
// always the same page. First in line, that one would pause every other
// render, forever: it is put off instead.
func (d *Dispatcher) fault(ctx context.Context, t Target, cause error) {
	d.mu.Lock()
	d.faults[t.AssetID]++
	stuck := d.faults[t.AssetID] >= maxFaults
	if stuck {
		delete(d.faults, t.AssetID)
	} else {
		d.paused = d.Writer.now().Add(faultPause)
	}
	d.mu.Unlock()
	if !stuck {
		d.Log.WarnContext(ctx, "render failed, pausing", "url", t.URL(), "err", cause)
		return
	}
	d.Log.WarnContext(ctx, "render failed again, put off", "url", t.URL(), "err", cause)
	if err := d.Writer.Postpone(context.WithoutCancel(ctx), t); err != nil {
		d.Log.ErrorContext(ctx, "render: putting off", "asset", t.AssetID, "err", err)
	}
}

// forgive ends a row of faults: the renderer answered about the page.
func (d *Dispatcher) forgive(t Target) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.faults, t.AssetID)
}

// write stores a result.
func (d *Dispatcher) write(ctx context.Context, t Target, res *model.Result) {
	shot, err := d.Writer.Shot(res)
	if err != nil {
		d.Log.WarnContext(ctx, "render: unusable screenshot, render kept without it", "url", t.URL(), "err", err)
	}
	if err := d.Writer.Result(ctx, t, res, shot); err != nil {
		d.Log.ErrorContext(ctx, "render: writing the result", "asset", t.AssetID, "err", err)
		return
	}
	if d.OnWritten != nil {
		d.OnWritten()
	}
}
