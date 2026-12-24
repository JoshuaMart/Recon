//go:build integration

package render

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/JoshuaMart/fingerprinter/model"

	"github.com/JoshuaMart/recon/internal/fingerprint"
)

// A render sends a browser to the target: the queue checks by itself that the
// target may take one, whatever wrote its date.
func TestOnlyWhatIsInScopeAndAliveIsRendered(t *testing.T) {
	f := setup(t)
	f.service(t, "in.example.com", 0)
	out, archived := f.service(t, "out.example.com", 0), f.service(t, "archived.example.com", 0)
	f.exec(t, `UPDATE asset_current SET scope_status = 'out_of_scope' WHERE asset_id = $1`, out)
	f.exec(t, `UPDATE asset_current SET lifecycle = 'archived' WHERE asset_id = $1`, archived)

	f.exec(t, `UPDATE program SET state = 'paused'`)
	f.pass(t)
	if got := f.scanner.took(); len(got) != 0 {
		t.Errorf("a paused program was sent %v", got)
	}
	f.exec(t, `UPDATE program SET state = 'active'`)
	f.pass(t)
	if got := f.scanner.took(); !slices.Equal(got, []string{"https://in.example.com/"}) {
		t.Errorf("rendered %v, want the asset in scope only", got)
	}
}

func TestTheQueueIsByPriorityThenAge(t *testing.T) {
	f := setup(t)
	f.Max = 1
	f.service(t, "older.example.com", 2*time.Hour)
	f.service(t, "newer.example.com", time.Hour)
	f.exec(t, `UPDATE asset_current SET render_priority = 2 WHERE asset_id = $1`, f.service(t, "asked.example.com", time.Minute))
	for range 3 {
		f.pass(t)
	}
	want := []string{"https://asked.example.com/", "https://older.example.com/", "https://newer.example.com/"}
	if got := f.scanner.took(); !slices.Equal(got, want) {
		t.Errorf("rendered %v, want %v", got, want)
	}
}

// A queue head held back by politeness must not idle the other slots.
func TestPolitenessDoesNotStarveOtherTargets(t *testing.T) {
	f := setup(t)
	f.Max = 8
	release := make(chan struct{})
	f.scanner.answer = func(context.Context, string) (*model.Result, error) {
		<-release
		return nil, fingerprint.ErrUnreachable
	}
	// More services on one domain than a page of the queue holds, due first,
	// and one elsewhere, due last.
	for i := range pageSize + 1 {
		f.service(t, fmt.Sprintf("h%d.example.com", i), time.Hour)
	}
	other := f.service(t, "www.other.org", 0)
	err := f.Pass(context.Background())
	f.mu.Lock()
	inflight, reached := len(f.inflight), f.inflight[other]
	f.mu.Unlock()
	close(release)
	f.wg.Wait()
	if err != nil {
		t.Fatal(err)
	}
	if inflight != perDomain+1 || !reached {
		t.Errorf("%d in flight, the other target among them: %v. Want the %d the domain may have, and the other", inflight, reached, perDomain)
	}
}

// Down, the renderer is asked how it is every 30 seconds, and nothing else. Up,
// once a minute.
func TestADownRendererPausesEverything(t *testing.T) {
	f := setup(t)
	id := f.service(t, "a.example.com", 0)
	f.scanner.down = context.DeadlineExceeded
	f.pass(t)
	f.after(t, faultPause-time.Second)
	f.pass(t)
	if got := f.scanner.took(); len(got) != 0 || f.scanner.asked != 1 || f.Status().Healthy {
		t.Errorf("down: rendered %v, asked %d times, healthy %v", got, f.scanner.asked, f.Status().Healthy)
	}
	f.scanner.down = nil
	f.after(t, time.Second)
	f.pass(t)
	if f.row(t, id).LastRenderAt == nil || !f.Status().Healthy {
		t.Errorf("back up: last render %v, healthy %v", f.row(t, id).LastRenderAt, f.Status().Healthy)
	}
	for _, step := range []struct {
		wait  time.Duration
		asked int
	}{{healthEvery - time.Second, 2}, {time.Second, 3}} {
		f.after(t, step.wait)
		f.pass(t)
		if f.scanner.asked != step.asked {
			t.Errorf("%s later: asked %d times, want %d", step.wait, f.scanner.asked, step.asked)
		}
	}
}

// Stopping keeps a render already paid for: the loop waits for it, and its
// write does not stop with the rest.
func TestAShutdownKeepsTheRenderInFlight(t *testing.T) {
	f := setup(t)
	id := f.service(t, "a.example.com", 0)
	ctx, stop := context.WithCancel(context.Background())
	f.scanner.answer = func(ctx context.Context, _ string) (*model.Result, error) {
		stop()
		<-ctx.Done()
		return page(), nil
	}
	f.Loop(ctx)
	if f.row(t, id).LastRenderAt == nil {
		t.Error("the render in flight was lost")
	}
}

// One the shutdown cut short is no one's fault: it stays due, without a pause
// or a mark against the page.
func TestARenderCutShortIsNotAFault(t *testing.T) {
	f := setup(t)
	id := f.service(t, "a.example.com", 0)
	ctx, stop := context.WithCancel(context.Background())
	f.scanner.answer = func(ctx context.Context, _ string) (*model.Result, error) {
		stop()
		return nil, ctx.Err()
	}
	if err := f.Pass(ctx); err != nil {
		t.Fatal(err)
	}
	f.wg.Wait()
	f.scheduled(t, id, 0, 0)
	if len(f.faults) != 0 || !f.paused.IsZero() {
		t.Errorf("faults %v, paused until %v", f.faults, f.paused)
	}
}
