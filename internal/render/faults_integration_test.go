//go:build integration

package render

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/JoshuaMart/fingerprinter/model"

	"github.com/JoshuaMart/recon/internal/fingerprint"
)

var errBrowser = errors.New("fingerprinter: scan: browser backend unreachable")

// A page the renderer always fails on is put off after a few tries: first in
// line, it would pause every other render, forever.
func TestAPageTheRendererFailsOnDoesNotStopTheOthers(t *testing.T) {
	f := setup(t)
	f.Max = 1
	bad, good := f.service(t, "bad.example.com", time.Hour), f.service(t, "good.example.com", 0)
	f.scanner.answer = func(_ context.Context, url string) (*model.Result, error) {
		if url == "https://bad.example.com/" {
			return nil, errBrowser
		}
		return page(), nil
	}
	for i := range maxFaults {
		f.pass(t)
		if i < maxFaults-1 {
			f.pass(t) // paused: nothing goes out
			f.after(t, faultPause)
		}
	}
	if got := f.scanner.took(); len(got) != maxFaults {
		t.Fatalf("rendered %v, want the failing page %d times", got, maxFaults)
	}
	f.scheduled(t, bad, 1, 6*time.Hour)
	f.pass(t)
	f.scheduled(t, good, 1, 6*time.Hour) // rendered, without its screenshot
	if f.row(t, good).LastRenderAt == nil {
		t.Error("the other service was never rendered")
	}
	if n := f.count(t, `SELECT count(*) FROM observation WHERE asset_id = $1`, bad); n != 0 {
		t.Error("a fault of the renderer was observed on the target")
	}
}

// Only failures in a row accuse the page: any answer about it, good or bad,
// starts the count over.
func TestAnAnswerEndsARowOfFaults(t *testing.T) {
	for name, answer := range map[string]error{"unreachable": fingerprint.ErrUnreachable, "rendered": nil} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			id := f.service(t, "a.example.com", 0)
			for _, err := range []error{errBrowser, errBrowser, answer, errBrowser, errBrowser} {
				f.scanner.answers(page(), err)
				f.pass(t)
				f.after(t, 6*time.Hour)
			}
			// Put off, the page would count a second failure.
			if c := f.row(t, id); c.RenderFailures != 1 || c.NextRenderAt.After(f.t) {
				t.Errorf("%d failures, next %v: want the page still due after two faults", c.RenderFailures, c.NextRenderAt)
			}
		})
	}
}

// brokenStorage takes no file.
type brokenStorage struct{ fingerprint.Storage }

func (brokenStorage) Put(context.Context, string, []byte) error { return errors.New("disk full") }

// A result that cannot be written leaves nothing behind and stays due. It is
// not the renderer's fault: the others go on.
func TestAResultThatCannotBeWrittenStaysDue(t *testing.T) {
	f := setup(t)
	written := 0
	f.OnWritten = func() { written++ }
	f.Writer.Storage = brokenStorage{f.files}
	id := f.service(t, "a.example.com", 0)
	f.scanner.answers(with(page(model.Technology{Name: "PHP"}), look(t, "left")), nil)
	f.pass(t)
	f.scheduled(t, id, 0, 0)
	if n := f.count(t, `SELECT (SELECT count(*) FROM observation) + (SELECT count(*) FROM asset_tech) + (SELECT count(*) FROM screenshot)`); n != 0 || written != 0 {
		t.Errorf("%d rows of a render that failed to write, announced %d times", n, written)
	}
	f.Writer.Storage = f.files
	f.pass(t)
	f.scheduled(t, id, 0, periodic)
	if written != 1 {
		t.Errorf("a render written was announced %d times: the saved searches wait for it", written)
	}
}

// What the database refuses while the renderer is asked for its version is a
// fault to report, not a renderer that is down.
func TestAFaultReadingTheVersionIsReported(t *testing.T) {
	f := setup(t)
	f.exec(t, `ALTER TABLE render_state RENAME TO render_state_gone`)
	if err := f.Pass(context.Background()); err == nil {
		t.Error("the pass said nothing")
	}
	if !f.Status().Healthy {
		t.Error("the renderer answered, and reads as down")
	}
}

func TestAMajorVersionMakesEverythingDue(t *testing.T) {
	f := setup(t)
	f.service(t, "a.example.com", 0)
	f.service(t, "b.example.com", 0)
	f.scanner.answers(with(page(), look(t, "left")), nil)
	f.pass(t)
	f.scanner.took()
	for _, step := range []struct {
		version string
		renders int
	}{
		{"v1.9.0", 0},
		{"v2.0.0", 2},
		{"b2d2e49", 0}, // a commit hash says nothing about what changed
	} {
		f.scanner.version = step.version
		f.after(t, healthEvery)
		f.pass(t)
		if got := f.scanner.took(); len(got) != step.renders {
			t.Errorf("version %s rendered %v, want %d", step.version, got, step.renders)
		}
	}
	// Never rendered, an asset takes its first render from its trigger only.
	f.exec(t, `UPDATE asset_current SET last_render_at = NULL, next_render_at = NULL WHERE key LIKE 'b.%'`)
	f.exec(t, `UPDATE render_state SET producer_version = 'v2.0.0'`)
	f.scanner.version = "v3.0.0"
	f.after(t, healthEvery)
	f.pass(t)
	if got := f.scanner.took(); !slices.Equal(got, []string{"https://a.example.com/"}) {
		t.Errorf("the next major rendered %v, want what had a render", got)
	}
}
