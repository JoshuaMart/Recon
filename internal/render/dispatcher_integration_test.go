//go:build integration

package render

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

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
	f.scanner.answer = func(context.Context, string) (*fingerprint.Result, error) {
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

// A 429 is about the renderer: nothing is written on the target, and two
// renders refused together slow the dispatcher once.
func TestABusyRendererIsLeftAlone(t *testing.T) {
	f := setup(t)
	a, b := f.service(t, "a.example.com", 0), f.service(t, "b.example.com", 0)
	due := f.t
	f.scanner.answers(nil, &fingerprint.BusyError{RetryAfter: time.Hour})
	f.pass(t)
	if got := f.Status().Limit; got != 2 {
		t.Errorf("limit = %d after one refusal of 4 slots, want 2", got)
	}
	if n := f.count(t, `SELECT count(*) FROM observation`); n != 0 {
		t.Errorf("a refusal wrote %d observations", n)
	}
	for _, c := range []string{f.row(t, a).NextRenderAt.UTC().String(), f.row(t, b).NextRenderAt.UTC().String()} {
		if c != due.String() {
			t.Errorf("a refused render moved to %s, want it still due at %s", c, due)
		}
	}

	// Retry-After is spread from half to one and a half times.
	f.scanner.took()
	f.scanner.answers(page(), nil)
	f.after(t, 29*time.Minute)
	f.pass(t)
	if got := f.scanner.took(); len(got) != 0 {
		t.Errorf("asked again during the pause: %v", got)
	}
	f.after(t, 62*time.Minute)
	f.pass(t)
	if got := f.scanner.took(); len(got) != 2 {
		t.Errorf("after the pause, rendered %v, want both", got)
	}
}

func TestTheLimitComesBackWithTheResults(t *testing.T) {
	f := setup(t)
	f.service(t, "a.example.com", 0)
	f.scanner.answers(nil, &fingerprint.BusyError{RetryAfter: time.Second})
	f.pass(t)
	target := Target{AssetID: f.service(t, "b.example.com", 0), ProgramID: f.program, Kind: "service"}
	// Halved from 4 to 2, then one more every raiseEvery, never past Max.
	for _, step := range []struct{ results, limit int }{{raiseEvery - 1, 2}, {1, 3}, {raiseEvery, 4}, {raiseEvery, 4}} {
		for range step.results {
			f.write(context.Background(), target, page())
		}
		if got := f.Status().Limit; got != step.limit {
			t.Errorf("limit = %d after %d results, want %d", got, f.successes, step.limit)
		}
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
	f.scanner.answer = func(ctx context.Context, _ string) (*fingerprint.Result, error) {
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
	f.scanner.answer = func(ctx context.Context, _ string) (*fingerprint.Result, error) {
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
