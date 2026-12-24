//go:build integration

package render

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JoshuaMart/recon/internal/fingerprint"
	"github.com/JoshuaMart/recon/internal/inventory"
	"github.com/JoshuaMart/recon/internal/store"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
	"github.com/JoshuaMart/recon/internal/store/storetest"
)

const (
	day = 24 * time.Hour
	// periodic is the wait after a render that worked: the fixture's jitter is
	// at its midpoint, which adds nothing.
	periodic = 21 * day
)

// fakeScanner answers in the Fingerprinter's place.
type fakeScanner struct {
	mu      sync.Mutex
	answer  func(ctx context.Context, url string) (*fingerprint.Result, error)
	urls    []string // asked for, in order
	version string
	down    error
	asked   int // health checks
}

func (f *fakeScanner) Scan(ctx context.Context, url string) (*fingerprint.Result, error) {
	f.mu.Lock()
	f.urls = append(f.urls, url)
	answer := f.answer
	f.mu.Unlock()
	return answer(ctx, url)
}

func (f *fakeScanner) Health(context.Context) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked++
	return f.version, f.down
}

// answers makes every render end the same way.
func (f *fakeScanner) answers(r *fingerprint.Result, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.answer = func(context.Context, string) (*fingerprint.Result, error) { return r, err }
}

// took is the URLs asked for since the last call.
func (f *fakeScanner) took() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	urls := f.urls
	f.urls = nil
	return urls
}

type fixture struct {
	*Dispatcher
	st      *store.Store
	program uuid.UUID
	scanner *fakeScanner
	files   fingerprint.Dir
	t       time.Time // the dispatcher's clock
}

// setup is an active program without assets, and a renderer that answers
// a page without a screenshot.
func setup(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{
		st: storetest.New(t), files: fingerprint.Dir{Root: t.TempDir()},
		scanner: &fakeScanner{version: "v1.4.0"}, t: time.Date(2026, 10, 2, 0, 0, 0, 0, time.UTC),
	}
	p, err := f.st.Q.CreateManualProgram(context.Background(), sqlcgen.CreateManualProgramParams{Name: "Example", Now: f.t})
	if err != nil {
		t.Fatal(err)
	}
	f.program = p.ID
	f.scanner.answers(page(), nil)
	f.Dispatcher = &Dispatcher{
		Writer: &Writer{
			Store: f.st, Storage: f.files, Settings: DefaultSettings,
			Now: func() time.Time { return f.t }, Rand: func() float64 { return 0.5 },
		},
		Scanner: f.scanner, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Max: 4, Tick: time.Hour,
	}
	f.after(t, 0)
	return f
}

// after moves the clock. The daily maintenance keeps the monthly partitions
// ahead of it: so does this.
func (f *fixture) after(t *testing.T, d time.Duration) {
	t.Helper()
	f.t = f.t.Add(d)
	if err := f.st.EnsurePartitions(context.Background(), f.t); err != nil {
		t.Fatal(err)
	}
}

// service adds an in-scope web service on port 443, due since a while.
func (f *fixture) service(t *testing.T, host string, since time.Duration) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := f.st.Pool.QueryRow(context.Background(), `
		WITH a AS (
		  INSERT INTO asset (program_id, kind, key, host, port, scheme, discovery_source, scope_status, first_seen, last_seen)
		  VALUES ($1, 'service', $2, $3, 443, 'https', 'manual', 'in_scope', $4, $4) RETURNING id)
		INSERT INTO asset_current (asset_id, program_id, kind, key, host, port, scheme, scope_status, lifecycle, http_state,
		                           first_seen, last_seen, lifecycle_since, next_render_at)
		SELECT id, $1, 'service', $2, $3, 443, 'https', 'in_scope', 'active', 'responding', $4, $4, $4, $5 FROM a
		RETURNING asset_id`,
		f.program, inventory.ServiceKey(host, 443), host, f.t, f.t.Add(-since)).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// pass starts what is due and waits until it ended.
func (f *fixture) pass(t *testing.T) {
	t.Helper()
	if err := f.Pass(context.Background()); err != nil {
		t.Fatal(err)
	}
	f.wg.Wait()
}

func (f *fixture) row(t *testing.T, id uuid.UUID) sqlcgen.AssetCurrent {
	t.Helper()
	c, err := f.st.Q.GetAssetCurrent(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// scheduled checks where a render leaves its asset: the failures in a row it
// counts, and the wait before the next one.
func (f *fixture) scheduled(t *testing.T, id uuid.UUID, failures int16, wait time.Duration) {
	t.Helper()
	c := f.row(t, id)
	if c.NextRenderAt == nil {
		t.Fatalf("%s has no next render", c.Key)
	}
	if got := c.NextRenderAt.Sub(f.t); c.RenderFailures != failures || got != wait {
		t.Errorf("%s: %d failures and the next render in %s, want %d and %s", c.Key, c.RenderFailures, got, failures, wait)
	}
}

func (f *fixture) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := f.st.Pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := f.st.Pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// page is a render of one page, without its screenshot.
func page(techs ...fingerprint.Technology) *fingerprint.Result {
	return &fingerprint.Result{
		Chain:        []fingerprint.Hop{{URL: "https://a.example.com/", StatusCode: 200, Headers: map[string]string{"Server": "nginx"}}},
		Technologies: techs,
		Cookies:      map[string]any{"session": "x"},
		Version:      "v1.4.0",
	}
}

// with gives a render a screenshot.
func with(r *fingerprint.Result, shot string) *fingerprint.Result {
	r.Screenshot = &shot
	return r
}

// look is a screenshot dark on one side, left, right or top: each is another page.
func look(t *testing.T, side string) string {
	t.Helper()
	const w, h = 640, 400 // wider than a thumbnail
	half := map[string]image.Rectangle{
		"left": image.Rect(0, 0, w/2, h), "right": image.Rect(w/2, 0, w, h), "top": image.Rect(0, 0, w, h/2),
	}[side]
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.Draw(img, half, image.NewUniform(color.Black), image.Point{}, draw.Src)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}
