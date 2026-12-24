//go:build integration

package runs_test

import (
	"bytes"
	"context"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/JoshuaMart/recon/internal/inventory"
	"github.com/JoshuaMart/recon/internal/scope"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// The dispatcher itself is tested in internal/render: here, what gives an asset
// its render date.

// renderable lists the assets due for a render within an hour of now, with
// their priority.
func renderable(t *testing.T, f *fixture) map[string]int16 {
	t.Helper()
	rows, err := f.st.Pool.Query(context.Background(),
		`SELECT key, render_priority FROM asset_current WHERE next_render_at <= $1`, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	due := map[string]int16{}
	var key string
	var priority int16
	if _, err := pgx.ForEachRow(rows, []any{&key, &priority}, func() error { due[key] = priority; return nil }); err != nil {
		t.Fatal(err)
	}
	return due
}

// The recon finds two web services and a database, which speaks no HTTP and has
// no page to render.
func TestARenderIsDueForEachWebServiceOfAnActiveProgram(t *testing.T) {
	ctx := context.Background()
	f := setup(t, readFixture(t))
	f.recon(t)
	check := func(when string, priority int16, want ...string) {
		t.Helper()
		due := renderable(t, f)
		for key, p := range due {
			if p != priority {
				t.Errorf("%s: %s has priority %d, want %d", when, key, p, priority)
			}
		}
		got := slices.Sorted(maps.Keys(due))
		if !slices.Equal(got, want) {
			t.Errorf("%s: due %v, want %v", when, got, want)
		}
	}
	setState := func(state string) {
		t.Helper()
		now := time.Now().UTC()
		if _, err := f.st.Q.UpdateProgram(ctx, sqlcgen.UpdateProgramParams{ID: f.program.ID, Name: f.program.Name, State: state, Now: now}); err != nil {
			t.Fatal(err)
		}
		if err := inventory.SyncSchedule(ctx, f.st.Q, f.program.ID, now); err != nil {
			t.Fatal(err)
		}
	}
	web := []string{"api.example.com:443/tcp", "api.example.com:80/tcp"}
	check("after the recon", 1, web...)
	setState("paused")
	check("paused", 0)
	// Back, they are rendered again without passing before anything new.
	setState("active")
	check("active again", 0, web...)
}

// The browser looks again only when the answer moved: each render is a visit to
// the target. A declared URL goes with its service.
func TestAnAnswerThatMovedIsRenderedAgain(t *testing.T) {
	ctx := context.Background()
	fx := readFixture(t)
	moved := bytes.Replace(fx, []byte(`"title": "API"`), []byte(`"title": "API v3"`), 1)
	if bytes.Equal(moved, fx) {
		t.Fatal("the title was not replaced")
	}
	f := setup(t, fx, fx, moved)
	now := time.Now().UTC()
	declared := scope.Rule{Kind: scope.Include, Matcher: scope.URLPrefix, Pattern: "https://api.example.com/app"}
	if _, err := scope.OpenRule(ctx, f.st.Q, f.program.ID, declared, "local", nil, now); err != nil {
		t.Fatal(err)
	}
	if _, err := inventory.Refresh(ctx, f.st.Q, f.program, "off", now); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		report string
		due    []string
	}{
		{"the first", []string{"api.example.com:443/tcp", "api.example.com:80/tcp", "https://api.example.com/app"}},
		{"the same", nil},
		{"another title", []string{"api.example.com:443/tcp", "https://api.example.com/app"}},
	} {
		r := f.recon(t)
		got := slices.Sorted(maps.Keys(renderable(t, f)))
		if !slices.Equal(got, step.due) || summary(t, r).RendersTriggered != len(step.due) {
			t.Errorf("%s: due %v, %d counted, want %v", step.report, got, summary(t, r).RendersTriggered, step.due)
		}
		if _, err := f.st.Pool.Exec(ctx, `UPDATE asset_current SET next_render_at = NULL`); err != nil { // rendered
			t.Fatal(err)
		}
	}
}
