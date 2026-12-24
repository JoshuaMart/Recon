//go:build integration

package runs_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/JoshuaMart/recon/internal/ingest"
	"github.com/JoshuaMart/recon/internal/inventory"
	"github.com/JoshuaMart/recon/internal/runs"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// A target the run never measures must not stay due: the next tick would queue
// it again at once, forever. One it never reached is tried again within hours,
// one whose resolver failed was measured and waits its turn.
func TestUnreachedTargetsDoNotLoop(t *testing.T) {
	for name, tc := range map[string]struct {
		host func(string) ingest.Host
		soon bool
	}{
		"resolver error": {func(n string) ingest.Host {
			return ingest.Host{Host: n, Status: "discovered", Reason: "resolver_error"}
		}, false},
		"deadline": {func(n string) ingest.Host { return ingest.Host{Host: n, Status: "discovered"} }, true},
		"absent":   {func(string) ingest.Host { return ingest.Host{Host: "elsewhere.example.com", Status: "live"} }, true},
	} {
		t.Run(name, func(t *testing.T) {
			w := &world{host: func(string) ingest.Host { return live() }}
			f, c := verifyFixture(t, w)
			pass(t, f, c)
			w.answerWith(tc.host)
			_, _, at := pass(t, f, c)
			next := time.Time{}
			res, full := dueOf(t, f, "db.example.com")
			for _, d := range []*time.Time{res, full} {
				if d != nil && (next.IsZero() || d.Before(next)) {
					next = *d
				}
			}
			if !next.After(at.Add(time.Second)) {
				t.Fatalf("after the pass at %v the host is due at %v and %v", at, res, full)
			}
			if in := next.Sub(at); (in < 2*time.Hour) != tc.soon {
				t.Errorf("due again in %s, want within hours: %v", in, tc.soon)
			}
			if host := current(t, f.st, f.program.ID, "fqdn", "db.example.com"); host.Lifecycle != "active" {
				t.Errorf("an unmeasured host moved to %s", host.Lifecycle)
			}
		})
	}
}

// A verification queued when its program is paused is never claimed, and only
// one may wait over all programs: it must not hold the others.
func TestAPausedProgramDoesNotBlockTheOthers(t *testing.T) {
	ctx := context.Background()
	w := &world{host: func(n string) ingest.Host { h := live(); h.Host = n; return h }}
	f, c := verifyFixture(t, w)
	other, err := f.st.Q.CreateManualProgram(ctx, sqlcgen.CreateManualProgramParams{Name: "Other", Now: c.now()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.st.Pool.Exec(ctx, `
		WITH a AS (INSERT INTO asset (program_id, kind, key, host, discovery_source, scope_status, first_seen, last_seen)
		  VALUES ($1, 'fqdn', 'www.other.org', 'www.other.org', 'manual', 'in_scope', $2, $2) RETURNING id)
		INSERT INTO asset_current (asset_id, program_id, kind, key, host, scope_status, lifecycle, first_seen, last_seen, lifecycle_since, next_resolve_at)
		SELECT id, $1, 'fqdn', 'www.other.org', 'www.other.org', 'in_scope', 'active', $2, $2, $2, $2 FROM a`, other.ID, c.now()); err != nil {
		t.Fatal(err)
	}
	if _, err := f.st.Pool.Exec(ctx, `INSERT INTO run (program_id, kind, stage, targets, trigger, queued_at)
		VALUES ($1, 'verification', 'resolve', '{db.example.com}', 'schedule', $2)`, f.program.ID, c.now()); err != nil {
		t.Fatal(err)
	}
	if _, err := f.st.Pool.Exec(ctx, `UPDATE program SET state = 'paused' WHERE id = $1`, f.program.ID); err != nil {
		t.Fatal(err)
	}
	c.set(c.now().Add(time.Second))
	if err := f.sched.Pass(ctx); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, f)
	var n int
	_ = f.st.Pool.QueryRow(ctx, `SELECT count(*) FROM run WHERE program_id = $1 AND state = 'succeeded'`, other.ID).Scan(&n)
	if n != 1 {
		t.Errorf("the other program had %d verifications, want 1", n)
	}
}

type brokenRunner struct{ calls int }

func (b *brokenRunner) Run(context.Context, runs.Request) ([]byte, error) {
	b.calls++
	return nil, errors.New("connection refused")
}

// FastRecon is down: the hosts stay due, and the same run must not be queued
// again at each pass.
func TestFailedVerificationsBackOff(t *testing.T) {
	ctx := context.Background()
	w := &world{host: func(string) ingest.Host { return live() }}
	f, c := verifyFixture(t, w)
	b := &brokenRunner{}
	f.sched.Runner = b
	if _, err := f.st.Pool.Exec(ctx, `UPDATE asset_current SET next_resolve_at = $1 WHERE key = 'db.example.com'`, c.now()); err != nil {
		t.Fatal(err)
	}
	// An hour of passes, one every 30 seconds: tries at 0, 1, 3, 7, 15 and 31
	// minutes, then every half hour.
	for range 120 {
		c.set(c.now().Add(30 * time.Second))
		if err := f.sched.Pass(ctx); err != nil {
			t.Fatal(err)
		}
		waitIdle(t, f)
	}
	if b.calls != 6 {
		t.Errorf("%d runs in an hour of failures, want 6", b.calls)
	}
	// It works again: the next try is taken, and the count starts over.
	f.sched.Runner = w
	c.set(c.now().Add(31 * time.Minute))
	if err := f.sched.Pass(ctx); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, f)
	waiting, err := f.st.Q.WaitingPrograms(ctx, sqlcgen.WaitingProgramsParams{Kind: "verification", Now: c.now()})
	if err != nil || len(waiting) != 0 || len(w.stages) != 1 {
		t.Errorf("after a success: waiting %v %v, stages %v", waiting, err, w.stages)
	}
}

// A program paused while its run is out gets no due date back from the report.
func TestAReportAfterAPauseSchedulesNothing(t *testing.T) {
	ctx := context.Background()
	w := &world{host: func(string) ingest.Host { return live() }}
	f, c := verifyFixture(t, w)
	w.host = func(string) ingest.Host {
		if _, err := f.st.Pool.Exec(ctx, `UPDATE program SET state = 'paused' WHERE id = $1`, f.program.ID); err != nil {
			t.Error(err)
		}
		if err := inventory.SyncSchedule(ctx, f.st.Q, f.program.ID, c.now()); err != nil {
			t.Error(err)
		}
		return live()
	}
	pass(t, f, c)
	if res, full := dueOf(t, f, "db.example.com"); res != nil || full != nil {
		t.Errorf("due dates on a paused program: %v %v", res, full)
	}
}
