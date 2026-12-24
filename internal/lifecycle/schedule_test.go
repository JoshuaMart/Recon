package lifecycle

import (
	"testing"
	"time"
)

func half() float64 { return 0.5 } // no jitter

func TestScheduleActive(t *testing.T) {
	c := DefaultCadences
	keep := t0.Add(48 * time.Hour)
	p := c.Schedule(Input{State: Active, Previous: Active, Stage: "resolve", NextFull: &keep}, t0, half)
	if !p.NextResolve.Equal(t0.Add(24*time.Hour)) || !p.NextFull.Equal(keep) {
		t.Errorf("after a resolve the full date is kept: %v %v", p.NextResolve, p.NextFull)
	}
	p = c.Schedule(Input{State: Active, Previous: Active, Stage: "full", NextFull: &keep}, t0, half)
	if !p.NextFull.Equal(t0.Add(72 * time.Hour)) {
		t.Errorf("after a full: %v", p.NextFull)
	}
}

// Fifty names of one certificate answer at once: their fulls are spread over
// the window, not all at its start.
func TestAPromotionSpreadsItsFull(t *testing.T) {
	for _, previous := range []string{Candidate, Archived} {
		for rnd, want := range map[float64]time.Duration{0: 0, 0.5: 150 * time.Second} {
			p := DefaultCadences.Schedule(Input{State: Active, Previous: previous, Stage: "resolve"}, t0, func() float64 { return rnd })
			if got := p.NextFull.Sub(t0); got != want {
				t.Errorf("%s promoted, random %.1f: full in %s, want %s", previous, rnd, got, want)
			}
		}
	}
}

func TestScheduleCandidateCurveThenGivesUp(t *testing.T) {
	c := DefaultCadences
	first := t0
	now := t0
	tier := 0
	for i, want := range c.Candidate {
		p := c.Schedule(Input{State: Candidate, Tier: tier, FirstSeen: first}, now, half)
		if p.Archive || !p.NextResolve.Equal(now.Add(want)) {
			t.Fatalf("rung %d = %+v, want +%s", i, p, want)
		}
		now, tier = *p.NextResolve, p.Tier
	}
	// The curve sums to about four days: before the give-up age it waits on the last rung.
	if p := c.Schedule(Input{State: Candidate, Tier: tier, FirstSeen: first}, now, half); p.Archive {
		t.Fatal("archived before the give-up age")
	}
	if p := c.Schedule(Input{State: Candidate, Tier: tier, FirstSeen: first}, t0.Add(15*24*time.Hour), half); !p.Archive {
		t.Fatal("not archived after the give-up age")
	}
}

// Dormant assets cost one full a week, archived ones nothing.
func TestScheduleDormantAndArchived(t *testing.T) {
	soon := t0.Add(time.Hour)
	for _, state := range []string{Inactive, Unobservable} {
		p := DefaultCadences.Schedule(Input{State: state, Stage: "resolve", Tier: 3, NextFull: &soon}, t0, half)
		if p.NextResolve != nil || !p.NextFull.Equal(t0.Add(7*24*time.Hour)) || p.Tier != 0 {
			t.Errorf("%s = %+v, want a full in a week and nothing else", state, p)
		}
	}
	if p := DefaultCadences.Schedule(Input{State: Archived, Stage: "full", NextFull: &soon}, t0, half); p != (Plan{}) {
		t.Errorf("archived = %+v, want no date", p)
	}
}

func TestScheduleFlappingUsesTheCheapestStage(t *testing.T) {
	c := DefaultCadences
	p := c.Schedule(Input{State: Flapping, Stage: "resolve", Failing: map[string]bool{"dns": true}}, t0, half)
	if !p.NextResolve.Equal(t0.Add(15*time.Minute)) || !p.NextFull.Equal(t0.Add(72*time.Hour)) {
		t.Errorf("dns failing: %+v", p)
	}
	p = c.Schedule(Input{State: Flapping, Failing: map[string]bool{"tcp": true}}, t0, half)
	if !p.NextFull.Equal(t0.Add(time.Hour)) {
		t.Errorf("tcp failing: full must respect the 1 h floor, got %v", p.NextFull)
	}
	p = c.Schedule(Input{State: Flapping, Tier: 99, Failing: map[string]bool{"dns": true}}, t0, half)
	if !p.NextResolve.Equal(t0.Add(24 * time.Hour)) {
		t.Errorf("past the curve it stays on its last rung: %v", p.NextResolve)
	}
}

// Only a full sees the ports: a resolve in between must not put it off.
func TestAResolveDoesNotPushAFailingFullBack(t *testing.T) {
	soon := t0.Add(2 * time.Hour)
	p := DefaultCadences.Schedule(Input{
		State: Flapping, Previous: Flapping, Stage: "resolve", Tier: 3, Failing: map[string]bool{"tcp": true}, NextFull: &soon,
	}, t0, half)
	if !p.NextFull.Equal(soon) {
		t.Errorf("the full due in 2 h moved to %s after a resolve that saw no port", p.NextFull.Sub(t0))
	}
}

// A failing service brings its host back along the flapping curve, never sooner
// than the floor: 1 h, 1 h, 6 h, 24 h.
func TestRecheckFollowsTheFlappingCurve(t *testing.T) {
	c := DefaultCadences
	for failures, want := range map[int]time.Duration{0: time.Hour, 1: time.Hour, 2: time.Hour, 3: 6 * time.Hour, 4: 24 * time.Hour, 40: 24 * time.Hour} {
		if got := c.Recheck(failures, t0, half).Sub(t0); got != want {
			t.Errorf("after %d failures: %s, want %s", failures, got, want)
		}
	}
}

func TestJitterSpreads(t *testing.T) {
	c := DefaultCadences
	lo := c.Schedule(Input{State: Active, Stage: "full"}, t0, func() float64 { return 0 })
	hi := c.Schedule(Input{State: Active, Stage: "full"}, t0, func() float64 { return 0.999 })
	if !lo.NextFull.Before(*hi.NextFull) || lo.NextFull.Before(t0.Add(64*time.Hour)) || hi.NextFull.After(t0.Add(80*time.Hour)) {
		t.Errorf("jitter range: %v .. %v", lo.NextFull, hi.NextFull)
	}
}

// Whatever the state, the stage that just ran never stays due: a date at or
// before now would make the host due again at once, in a loop. A resolve only
// runs when no full is due, so its input has the full date ahead.
func TestNoDateStaysInThePast(t *testing.T) {
	c := DefaultCadences
	past, ahead := t0.Add(-time.Hour), t0.Add(time.Hour)
	for _, state := range []string{Active, Flapping, Inactive, Unobservable, Candidate} {
		for _, stage := range []string{"resolve", "full"} {
			for _, failing := range []map[string]bool{{}, {"dns": true}, {"tcp": true}} {
				full := &past
				if stage == "resolve" {
					full = &ahead
				}
				p := c.Schedule(Input{
					State: state, Previous: state, Stage: stage, Failing: failing,
					FirstSeen: t0, NextResolve: &past, NextFull: full,
				}, t0, half)
				for name, d := range map[string]*time.Time{"resolve": p.NextResolve, "full": p.NextFull} {
					if d != nil && !d.After(t0) {
						t.Errorf("%s after %s, failing %v: next %s at %v, not after now", state, stage, failing, name, d)
					}
				}
			}
		}
	}
}

func TestPromotionByAFullNeedsNoSecondFull(t *testing.T) {
	p := DefaultCadences.Schedule(Input{State: Active, Previous: Candidate, Stage: "full"}, t0, half)
	if !p.NextFull.Equal(t0.Add(72 * time.Hour)) {
		t.Errorf("a full that promoted already found the ports: next full %v", p.NextFull)
	}
}

// A host the run never reached is tried again soon, by the stage that missed
// it, and the date of the other stage stays: unless it is past, which would make
// the host due at once.
func TestRetryMovesTheStageThatMissedTheHost(t *testing.T) {
	past, ahead := t0.Add(-time.Hour), t0.Add(5*time.Hour)
	for _, tc := range []struct {
		name          string
		stage         string
		resolve, full *time.Time
		wantR, wantF  time.Duration // 0: no date
	}{
		{"a resolve", "resolve", &past, &ahead, 15 * time.Minute, 5 * time.Hour},
		{"a resolve, no full planned", "resolve", &past, nil, 15 * time.Minute, 0},
		{"a full, the resolve ahead", "full", &ahead, &past, 5 * time.Hour, time.Hour},
		{"a full, the resolve due too", "full", &past, &past, 15 * time.Minute, time.Hour},
		{"a full, the resolve due now", "full", &t0, &past, 15 * time.Minute, time.Hour},
		{"a full of a dormant host", "full", nil, &past, 0, time.Hour},
	} {
		r, f := DefaultCadences.Retry(tc.stage, tc.resolve, tc.full, t0, half)
		for _, d := range []struct {
			stage string
			got   *time.Time
			want  time.Duration
		}{{"resolve", r, tc.wantR}, {"full", f, tc.wantF}} {
			switch {
			case d.want == 0 && d.got != nil:
				t.Errorf("%s: %s in %s, want none", tc.name, d.stage, d.got.Sub(t0))
			case d.want != 0 && (d.got == nil || d.got.Sub(t0) != d.want):
				t.Errorf("%s: %s at %v, want in %s", tc.name, d.stage, d.got, d.want)
			}
		}
	}
}
