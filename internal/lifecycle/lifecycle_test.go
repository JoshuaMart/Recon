package lifecycle

import (
	"slices"
	"testing"
	"time"
)

var t0 = time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)

type step struct {
	outcome string
	after   time.Duration
}

// run applies steps on the dns layer of an fqdn and returns the states it went
// through.
func run(start string, steps ...step) []string {
	state, l := start, Layer{}
	var out []string
	for _, s := range steps {
		now := t0.Add(s.after)
		l = Apply(l, s.outcome, now, true)
		state = Verdict("fqdn", state, map[string]Layer{"dns": l}, s.outcome == OK, now)
		out = append(out, state)
	}
	return out
}

func TestTakenDownGoesFlappingThenInactive(t *testing.T) {
	got := run(Active,
		step{Fail, 0}, step{Fail, 15 * time.Minute}, step{Fail, 75 * time.Minute},
		step{Fail, 7 * time.Hour}, step{Fail, 25 * time.Hour})
	want := []string{Flapping, Flapping, Flapping, Flapping, Inactive}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// Both conditions hold a death back: enough failures too soon, or enough time
// with too few of them.
func TestADeathNeedsThreeFailuresAndADay(t *testing.T) {
	for _, tc := range []struct {
		name  string
		steps []step
		want  string
	}{
		{"three in an hour", []step{{Fail, 0}, {Fail, 15 * time.Minute}, {Fail, time.Hour}}, Flapping},
		{"three, a minute short of a day", []step{{Fail, 0}, {Fail, time.Hour}, {Fail, 24*time.Hour - time.Minute}}, Flapping},
		{"three over a day", []step{{Fail, 0}, {Fail, time.Hour}, {Fail, 24 * time.Hour}}, Inactive},
		{"two in a month", []step{{Fail, 0}, {Fail, 30 * 24 * time.Hour}}, Flapping},
		// The day counts from the first failure of this run of them.
		{"a success in between starts over", []step{{Fail, 0}, {Fail, time.Hour}, {OK, 20 * time.Hour}, {Fail, 21 * time.Hour}, {Fail, 22 * time.Hour}, {Fail, 25 * time.Hour}}, Flapping},
	} {
		if got := run(Active, tc.steps...); got[len(got)-1] != tc.want {
			t.Errorf("%s: %v, want %s", tc.name, got, tc.want)
		}
	}
}

func TestOneSuccessRestores(t *testing.T) {
	got := run(Active, step{Fail, 0}, step{Fail, time.Hour}, step{OK, 2 * time.Hour})
	if got[2] != Active {
		t.Errorf("got %v", got)
	}
}

func TestTimeoutsNeverKill(t *testing.T) {
	var steps []step
	for i := range 20 {
		steps = append(steps, step{Error, time.Duration(i) * 24 * time.Hour})
	}
	got := run(Active, steps...)
	for i, s := range got {
		if s == Inactive || s == Flapping {
			t.Fatalf("step %d is %s: a timeout is not informative", i, s)
		}
	}
	if got[1] != Active || got[2] != Unobservable {
		t.Errorf("got %v, want unobservable from the third error", got[:4])
	}
	if s := run(Unobservable, step{OK, 0}); s[0] != Active {
		t.Errorf("one success leaves unobservable, got %v", s)
	}
}

func TestCandidateHasTwoExits(t *testing.T) {
	var steps []step
	for i := range 6 {
		steps = append(steps, step{Fail, time.Duration(i) * 24 * time.Hour})
	}
	for _, s := range run(Candidate, steps...) {
		if s != Candidate {
			t.Fatalf("a failing candidate became %s", s)
		}
	}
	if s := run(Candidate, step{OK, 0}); s[0] != Active {
		t.Errorf("an answering candidate = %v", s)
	}
}

func TestArchivedRevivesOnSuccessOnly(t *testing.T) {
	if s := run(Archived, step{Error, 0}, step{Fail, time.Hour}); s[1] != Archived {
		t.Errorf("got %v", s)
	}
	if s := run(Archived, step{OK, 0}); s[0] != Active {
		t.Errorf("got %v", s)
	}
}

// A service that died with its host has clean counters: an inconclusive result,
// a failed render say, must not bring it back.
func TestInactiveRevivesOnSuccessOnly(t *testing.T) {
	clean := map[string]Layer{"http": {}, "fingerprint": {NonInformative: 1}}
	if s := Verdict("service", Inactive, clean, false, t0); s != Inactive {
		t.Errorf("one error made it %s", s)
	}
	if s := Verdict("service", Inactive, map[string]Layer{"http": {Informative: 1, FirstFailure: &t0}}, false, t0); s != Inactive {
		t.Errorf("one failure made it %s", s)
	}
	if s := Verdict("service", Inactive, clean, true, t0); s != Active {
		t.Errorf("an answer made it %s", s)
	}
}

// A recon lists names it does not measure with care: it counts nothing, and
// what answers it still clears the failures of the verifications.
func TestAReconOnlyResets(t *testing.T) {
	before := Layer{Informative: 2, NonInformative: 1, FirstFailure: &t0}
	for _, outcome := range []string{Fail, Error} {
		if got := Apply(before, outcome, t0.Add(48*time.Hour), false); got != before {
			t.Errorf("a recon's %s moved the counters: %+v", outcome, got)
		}
	}
	now := t0.Add(48 * time.Hour)
	if got := Apply(before, OK, now, false); got.Informative != 0 || got.NonInformative != 0 || got.FirstFailure != nil || !got.LastOK.Equal(now) {
		t.Errorf("a recon's ok left %+v", got)
	}
}

// Three timeouts in a row make an asset unobservable. A refusal between them is
// an answer: the run starts over.
func TestAFailureEndsARunOfErrors(t *testing.T) {
	l := Layer{}
	for _, outcome := range []string{Error, Error, Fail, Error} {
		l = Apply(l, outcome, t0, true)
	}
	if l.NonInformative != 1 || l.Informative != 1 {
		t.Errorf("counters = %+v, want one of each", l)
	}
}

func TestWorstLayerWins(t *testing.T) {
	// Behind a CDN: dns and tcp answer, http says the origin is gone.
	layers := map[string]Layer{
		"dns":  {LastOK: &t0},
		"tcp":  {LastOK: &t0},
		"http": {Informative: 3, FirstFailure: &t0},
	}
	if s := Verdict("service", Active, layers, true, t0.Add(25*time.Hour)); s != Inactive {
		t.Errorf("got %s", s)
	}
	layers["http"] = Layer{}
	layers["fingerprint"] = Layer{Informative: 9, FirstFailure: &t0}
	if s := Verdict("service", Active, layers, true, t0.Add(25*time.Hour)); s != Active {
		t.Errorf("the fingerprint layer moved the asset to %s", s)
	}
}

func TestServiceUnobservableNeedsBothObservers(t *testing.T) {
	layers := map[string]Layer{"http": {NonInformative: 5}}
	if s := Verdict("service", Active, layers, false, t0); s != Active {
		t.Errorf("with the renderer never run, got %s", s)
	}
	layers["fingerprint"] = Layer{NonInformative: 3}
	if s := Verdict("service", Active, layers, false, t0); s != Unobservable {
		t.Errorf("both observers failing, got %s", s)
	}
}
