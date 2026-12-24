package render

import (
	"context"
	"fmt"
	"time"

	"github.com/JoshuaMart/recon/internal/fingerprint"
)

// healthDue says whether to ask the renderer how it is: once a minute while it
// answers, at each pass while it does not, which its pause spaces out.
func (d *Dispatcher) healthDue(now time.Time) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.healthy && now.Sub(d.lastHealth) < healthEvery {
		return false
	}
	d.lastHealth = now
	return true
}

// checkHealth asks whether the browsers answer, and for the version of the
// library that drives them. Down, it pauses everything,
// which is a state and not an error: up is false.
func (d *Dispatcher) checkHealth(ctx context.Context, now time.Time) (up bool, err error) {
	hctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	version, down := d.Scanner.Health(hctx)
	d.mu.Lock()
	// Logged on the transition only, not on every check while it stays down.
	report := down != nil && (d.healthy || !d.checked)
	d.healthy, d.checked = down == nil, true
	if down != nil {
		d.paused = now.Add(faultPause)
	}
	d.mu.Unlock()
	if down != nil {
		if report {
			d.Log.WarnContext(ctx, "browsers unreachable, renders paused", "err", down)
		}
		return false, nil
	}
	return true, d.takeVersion(ctx, version, now)
}

// takeVersion stores the renderer's version. A new major makes everything due
// again.
func (d *Dispatcher) takeVersion(ctx context.Context, version string, now time.Time) error {
	q := d.Writer.Store.Q
	stored, err := q.GetRenderVersion(ctx)
	if err != nil {
		return fmt.Errorf("renderer version: %w", err)
	}
	if stored != nil && *stored == version {
		return nil
	}
	if stored != nil && majorMoved(*stored, version) {
		n, err := q.RerenderAll(ctx, now)
		if err != nil {
			return fmt.Errorf("new renderer version: %w", err)
		}
		d.Log.InfoContext(ctx, "fingerprinter major version changed, everything due again", "from", *stored, "to", version, "assets", n)
	}
	if err := q.SetRenderVersion(ctx, &version); err != nil {
		return fmt.Errorf("renderer version: %w", err)
	}
	return nil
}

func majorMoved(from, to string) bool {
	was, okWas := fingerprint.Major(from)
	is, okIs := fingerprint.Major(to)
	return okWas && okIs && was != is
}
