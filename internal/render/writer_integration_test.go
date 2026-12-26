//go:build integration

package render

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/JoshuaMart/fingerprinter/model"
	"github.com/jackc/pgx/v5"

	"github.com/JoshuaMart/recon/internal/fingerprint"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// changes lists what was recorded, as "kind name before>after", sorted.
func (f *fixture) changes(t *testing.T) []string {
	t.Helper()
	rows, err := f.st.Pool.Query(context.Background(), `
		SELECT concat_ws(' ', kind, COALESCE(after->>'name', before->>'name'),
		                 (before->>'version') || '>' || (after->>'version'), 'precision ' || (after->>'precision'))
		FROM change WHERE at = $1 ORDER BY 1`, f.t)
	if err != nil {
		t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestAFirstRenderFillsTheAsset(t *testing.T) {
	f := setup(t)
	id := f.service(t, "a.example.com", 0)
	f.exec(t, `UPDATE asset_current SET render_priority = 2, status_code = 403, title = 'Refused'`)
	r := with(page(
		model.Technology{Name: "Nginx", Version: "1.24", Category: "Web servers"},
		model.Technology{Name: "Cloudflare", Category: "WAF"},
	), look(t, "left"))
	r.Metadata = &model.Metadata{RobotsTXT: true}
	f.scanner.answers(r, nil)
	f.pass(t)

	f.scheduled(t, id, 0, periodic)
	c := f.row(t, id)
	if c.LastRenderAt == nil || !c.LastRenderAt.Equal(f.t) || c.RenderPriority != 0 {
		t.Errorf("last render %v, priority %d", c.LastRenderAt, c.RenderPriority)
	}
	if c.Waf == nil || *c.Waf != "cloudflare" || c.HasRobots == nil || !*c.HasRobots || !slices.Equal(c.CookieNames, []string{"session"}) {
		t.Errorf("projection: waf %v, robots %v, cookies %v", c.Waf, c.HasRobots, c.CookieNames)
	}
	// The probe's title is the one of its own page, not of this one.
	if c.PageStatus == nil || *c.PageStatus != 200 || c.PageTitle != nil || c.StatusCode == nil || *c.StatusCode != 403 {
		t.Errorf("shown %v %v, probed %v", c.PageStatus, c.PageTitle, c.StatusCode)
	}
	techs, err := f.st.Q.ListTech(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if len(techs) != 2 || techs[1].Name != "Nginx" || techs[1].Category != "Web servers" || !slices.Equal(techs[1].Version, []int32{1, 24}) {
		t.Errorf("technologies = %+v", techs)
	}
	if got := f.changes(t); len(got) != 0 {
		t.Errorf("a first render is a first sight, not %v", got)
	}
}

func TestTheSamePageWritesNothing(t *testing.T) {
	f := setup(t)
	f.service(t, "a.example.com", 0)
	f.scanner.answers(with(page(model.Technology{Name: "PHP", Version: "8.1"}), look(t, "left")), nil)
	for range 2 {
		f.pass(t)
		if got := f.changes(t); len(got) != 0 {
			t.Errorf("changes = %v", got)
		}
		f.after(t, periodic)
	}
	if len(f.scanner.took()) != 2 {
		t.Fatal("the page was not rendered twice")
	}
	if n := f.count(t, `SELECT count(*) FROM observation`); n != 1 {
		t.Errorf("%d observations of one page, want 1", n)
	}
	if n := f.count(t, `SELECT count(*) FROM screenshot`); n != 1 {
		t.Errorf("%d screenshots of one page, want 1", n)
	}
}

// Each technology that moved is its own change, and nothing else is: the page
// around them is the same.
func TestTechnologiesChangeOneByOne(t *testing.T) {
	f := setup(t)
	id := f.service(t, "a.example.com", 0)
	tech := func(name, version string) model.Technology {
		return model.Technology{Name: name, Version: version}
	}
	f.scanner.answers(with(page(tech("Nginx", "1.24"), tech("PHP", "8.1"), tech("jQuery", "3.6"), tech("React", "18")), look(t, "left")), nil)
	f.pass(t)
	f.after(t, periodic)
	f.scanner.answers(with(page(tech("Nginx", "1.24.0"), tech("PHP", "8.2"), tech("React", "18"), tech("Vue", "3")), look(t, "left")), nil)
	f.pass(t)
	want := []string{
		"tech_added Vue",
		"tech_removed jQuery",
		"tech_version_changed Nginx 1.24>1.24.0 precision true",
		"tech_version_changed PHP 8.1>8.2 precision false",
	}
	if got := f.changes(t); !slices.Equal(got, want) {
		t.Errorf("changes\n  got  %q\n  want %q", got, want)
	}
	techs, err := f.st.Q.ListTech(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, x := range techs {
		names = append(names, x.Name+" "+x.VersionRaw)
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"Nginx 1.24.0", "PHP 8.2", "React 18", "Vue 3"}) {
		t.Errorf("technologies = %q", names)
	}
}

// A failed render says nothing of the page: the next one compares with the last
// page seen.
func TestAFailedRenderIsNotAChangeOfThePage(t *testing.T) {
	f := setup(t)
	f.service(t, "a.example.com", 0)
	same := with(page(), look(t, "left"))
	moved := with(page(), look(t, "left"))
	moved.Cookies = map[string]string{"other": "x"}
	for i, step := range []struct {
		page    *model.Result
		changes []string
	}{
		{same, nil}, // the first page, after a failure
		{same, nil},
		{moved, []string{"render_changed"}},
	} {
		f.scanner.answers(nil, fingerprint.ErrUnreachable)
		f.pass(t)
		f.after(t, periodic)
		f.scanner.answers(step.page, nil)
		f.pass(t)
		if got := f.changes(t); !slices.Equal(got, step.changes) {
			t.Errorf("page %d, after a failure: changes %v, want %v", i, got, step.changes)
		}
		f.after(t, periodic)
	}
}

// A service that keeps refusing the browser is rendered less and less often,
// and never dies of it: only a render that works ends the row.
func TestTargetFailuresInARowBackOff(t *testing.T) {
	f := setup(t)
	id := f.service(t, "a.example.com", 0)
	f.scanner.answers(nil, &fingerprint.UnreachableError{Reason: "connection_refused"})
	for i, wait := range []time.Duration{6 * time.Hour, 12 * time.Hour, day} {
		f.pass(t)
		f.scheduled(t, id, int16(i+1), wait)
		f.after(t, wait)
	}
	if n := f.count(t, `SELECT count(*) FROM observation WHERE layer = 'fingerprint' AND outcome = 'error' AND data->>'browser' = 'connection_refused'`); n != 1 {
		t.Errorf("%d observations of one refusal that lasts, want 1", n)
	}
	layers, err := f.st.Q.GetLayers(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if len(layers) != 1 || layers[0].InformativeFailures != 0 || layers[0].NonInformativeFailures != 3 {
		t.Errorf("layers = %+v, want three failures that prove nothing", layers)
	}
	if c := f.row(t, id); c.Lifecycle != "active" {
		t.Errorf("render failures moved the service to %s", c.Lifecycle)
	}
	f.scanner.answers(with(page(), look(t, "left")), nil)
	f.pass(t)
	f.scheduled(t, id, 0, periodic)
}

// A page the renderer answered without a capture that can be read is kept, and
// rendered again soon.
func TestARenderWithoutItsCaptureIsRetried(t *testing.T) {
	f := setup(t)
	id := f.service(t, "a.example.com", 0)
	for _, step := range []struct {
		r        *model.Result
		failures int16
		wait     time.Duration
	}{
		{page(), 1, 6 * time.Hour},
		{with(page(), "bm90IGFuIGltYWdl"), 2, 12 * time.Hour}, // not an image
		{with(page(), look(t, "left")), 0, periodic},
	} {
		f.scanner.answers(step.r, nil)
		f.pass(t)
		f.scheduled(t, id, step.failures, step.wait)
		if c := f.row(t, id); c.LastRenderAt == nil || !c.LastRenderAt.Equal(f.t) {
			t.Errorf("last render %v, want now: the page was seen", c.LastRenderAt)
		}
		f.after(t, step.wait)
	}
}

// A redirect has no page of the target to capture: it is not retried. One made
// by JavaScript, an SSO login, is kept without the query that changes on every
// render.
func TestARedirectIsNotRetried(t *testing.T) {
	f := setup(t)
	id := f.service(t, "a.example.com", 0)
	http := page()
	http.Chain = append(http.Chain, model.Hop{URL: "https://a.example.com/login", StatusCode: 301})
	sso := page()
	sso.ExternalRedirect = "https://login.example.net/authorize?client=api&state=x1"
	for _, r := range []*model.Result{http, sso} {
		f.scanner.answers(r, nil)
		f.pass(t)
		f.scheduled(t, id, 0, periodic)
		f.after(t, periodic)
	}
	data, err := f.st.Q.LastData(context.Background(), sqlcgen.LastDataParams{AssetID: id, Layer: layer, Outcome: new("ok")})
	if err != nil {
		t.Fatal(err)
	}
	if n := f.count(t, `SELECT count(*) FROM (SELECT $1::jsonb AS d) x WHERE d->>'external_redirect' = 'https://login.example.net/authorize'`, data); n != 1 {
		t.Errorf("the last page does not say where it went: %s", data)
	}
}
