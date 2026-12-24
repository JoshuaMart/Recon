//go:build integration

package inventory_test

import (
	"context"
	"testing"
	"time"

	"github.com/JoshuaMart/recon/internal/inventory"
	"github.com/JoshuaMart/recon/internal/lifecycle"
	"github.com/JoshuaMart/recon/internal/scope"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// settling is a writer for passes, without jitter.
func (f *fixture) settling() *inventory.Writer {
	w := f.writer(apex)
	w.ProgramActive, w.Rand = true, func() float64 { return 0.5 }
	return w
}

// host declares a host and puts its current row in the state a test starts from.
func (f *fixture) host(t *testing.T, key, set string, args ...any) sqlcgen.AssetCurrent {
	t.Helper()
	f.declare(t, f.writer(apex), key)
	if _, err := f.st.Pool.Exec(context.Background(), `UPDATE asset_current SET `+set+` WHERE key = '`+key+`'`, args...); err != nil {
		t.Fatal(err)
	}
	return f.current(t, key)
}

func settle(t *testing.T, w *inventory.Writer, s inventory.Settle) string {
	t.Helper()
	_, after, err := w.Settle(context.Background(), s)
	if err != nil {
		t.Fatal(err)
	}
	return after
}

// A recon brings back what answers it, and leaves every state on the way to a
// death to verification, which measures with more care.
func TestAReconOnlyPromotes(t *testing.T) {
	f := setup(t)
	for before, want := range map[string]string{
		lifecycle.Candidate: lifecycle.Active, lifecycle.Archived: lifecycle.Active,
		lifecycle.Flapping: lifecycle.Flapping, lifecycle.Inactive: lifecycle.Inactive, lifecycle.Unobservable: lifecycle.Unobservable,
	} {
		h := f.host(t, before+".example.com", "lifecycle = $1", before)
		got := settle(t, f.settling(), inventory.Settle{ID: h.AssetID, Kind: "fqdn", Stage: "full", Outcomes: map[string]string{"dns": lifecycle.OK}})
		if stored := f.current(t, h.Key).Lifecycle; got != want || stored != want {
			t.Errorf("a recon that saw a host %s left it %s, stored %s; want %s", before, got, stored, want)
		}
	}
}

func TestACandidateLeavesAtTheEndOfItsCurve(t *testing.T) {
	f := setup(t)
	h := f.host(t, "never.example.com", "backoff_tier = 7, next_resolve_at = $1, first_seen = $2", f.now, f.now.Add(-15*24*time.Hour))
	got := settle(t, f.settling(), inventory.Settle{
		ID: h.AssetID, Kind: "fqdn", Stage: "resolve", Verify: true, Outcomes: map[string]string{"dns": lifecycle.Fail},
	})
	cur := f.current(t, h.Key)
	if got != lifecycle.Archived || cur.Lifecycle != lifecycle.Archived || cur.NextResolveAt != nil || cur.NextFullAt != nil {
		t.Errorf("%s, stored %s, due %v %v; want archived without a date", got, cur.Lifecycle, cur.NextResolveAt, cur.NextFullAt)
	}
	if n := f.count(t, `SELECT count(*) FROM change WHERE asset_id = $1 AND kind = 'lifecycle_changed' AND after->>'lifecycle' = 'archived'`, h.AssetID); n != 1 {
		t.Errorf("%d changes tell it, want 1", n)
	}
}

// A candidate far along its curve answers with every port refused: the flapping
// curve starts at its first rung, not a day away.
func TestANewStateStartsItsOwnCurve(t *testing.T) {
	f := setup(t)
	h := f.host(t, "late.example.com", "backoff_tier = 6, next_full_at = $1", f.now)
	got := settle(t, f.settling(), inventory.Settle{
		ID: h.AssetID, Kind: "fqdn", Stage: "full", Verify: true, Outcomes: map[string]string{"dns": lifecycle.OK, "tcp": lifecycle.Fail},
	})
	cur := f.current(t, h.Key)
	if got != lifecycle.Flapping || cur.BackoffTier != 1 || cur.NextFullAt == nil || !cur.NextFullAt.Equal(f.now.Add(time.Hour)) {
		t.Errorf("%s, tier %d, next full %v; want flapping, tier 1, in an hour", got, cur.BackoffTier, cur.NextFullAt)
	}
}

// Excluded while its run was out, a host must not get dates back from the
// report. A service never has any: it is measured with its host.
func TestOnlyAHostInScopeGetsDates(t *testing.T) {
	f := setup(t)
	out := f.host(t, "out.example.com", "scope_status = $1, next_full_at = $2", scope.OutOfScope, f.now)
	f.declare(t, f.writer(apex), "https://www.example.com/")
	svc := f.current(t, "www.example.com:443/tcp")
	settle(t, f.settling(), inventory.Settle{ID: out.AssetID, Kind: "fqdn", Stage: "full", Verify: true, Outcomes: map[string]string{"dns": lifecycle.OK}})
	settle(t, f.settling(), inventory.Settle{ID: svc.AssetID, Kind: "service", Stage: "full", Verify: true, Outcomes: map[string]string{"http": lifecycle.OK}})
	for _, key := range []string{out.Key, svc.Key} {
		if cur := f.current(t, key); cur.Lifecycle != lifecycle.Active || cur.NextResolveAt != nil || cur.NextFullAt != nil {
			t.Errorf("%s is %s, due %v %v; want active without a date", key, cur.Lifecycle, cur.NextResolveAt, cur.NextFullAt)
		}
	}
}

// A failing service hurries its host's full, and never delays one that is
// closer, nor schedules a host that is not to be probed.
func TestRecheckOnlyBringsAFullForward(t *testing.T) {
	f := setup(t)
	soon, later, hour := f.now.Add(10*time.Minute), f.now.Add(72*time.Hour), f.now.Add(time.Hour)
	for key, tc := range map[string]struct{ before, want *time.Time }{
		"later.example.com": {&later, &hour},
		"soon.example.com":  {&soon, &soon},
		"never.example.com": {nil, nil},
	} {
		h := f.host(t, key, "next_full_at = $1", tc.before)
		if err := f.settling().Recheck(context.Background(), h.AssetID, 1); err != nil {
			t.Fatal(err)
		}
		got := f.current(t, key).NextFullAt
		if (got == nil) != (tc.want == nil) || (got != nil && !got.Equal(*tc.want)) {
			t.Errorf("%s: next full %v, want %v", key, got, tc.want)
		}
	}
}
