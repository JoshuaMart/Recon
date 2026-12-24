package fingerprint

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/jpeg"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// page draws a fake page: a header bar and some blocks, with the text area
// shifted by offset pixels.
func page(t *testing.T, offset int, dark bool) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 1280, 800))
	bg := color.RGBA{250, 250, 250, 255}
	if dark {
		bg = color.RGBA{20, 20, 20, 255}
	}
	for y := range 800 {
		for x := range 1280 {
			c := bg
			switch {
			case y < 80:
				c = color.RGBA{30, 90, 200, 255}
			case x > 100+offset && x < 700+offset && y > 200 && y < 600 && (y/20)%2 == 0:
				c = color.RGBA{60, 60, 60, 255}
			}
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func TestPrepareAndCompare(t *testing.T) {
	a, err := Prepare(page(t, 0, false), 70)
	if err != nil {
		t.Fatal(err)
	}
	thumb, err := jpeg.DecodeConfig(bytes.NewReader(a.Thumb))
	if err != nil {
		t.Fatal(err)
	}
	if a.Width != 1280 || a.Height != 800 || thumb.Width != ThumbWidth || thumb.Height != 200 {
		t.Errorf("shot = %dx%d, thumb %dx%d", a.Width, a.Height, thumb.Width, thumb.Height)
	}
	same, _ := Prepare(page(t, 2, false), 70)
	other, _ := Prepare(page(t, 0, true), 70)
	if d := Distance(a.PHash, same.PHash); d > SameImage {
		t.Errorf("a two-pixel shift is the same page, distance %d", d)
	}
	if d := Distance(a.PHash, other.PHash); d <= SameImage {
		t.Errorf("a dark theme is another page, distance %d", d)
	}
}

// A key comes from the address of a request: none may leave the directory.
func TestDirRefusesTraversal(t *testing.T) {
	d := Dir{Root: t.TempDir()}
	for _, k := range []string{"../etc/passwd", "a/b.jpg", `a\b.jpg`, "..secret", "..", "ab"} {
		_, get := d.Get(t.Context(), k)
		for name, err := range map[string]error{"put": d.Put(t.Context(), k, []byte("x")), "get": get, "delete": d.Delete(t.Context(), k)} {
			if err == nil || !strings.Contains(err.Error(), "bad storage key") {
				t.Errorf("%s %q: %v, want it refused", name, k, err)
			}
		}
	}
}

func TestDirStoresListsAndDeletes(t *testing.T) {
	ctx := t.Context()
	d := Dir{Root: filepath.Join(t.TempDir(), "not yet")}
	keys := func() (out []string) {
		t.Helper()
		if err := d.List(ctx, func(key string, _ time.Time) error { out = append(out, key); return nil }); err != nil {
			t.Fatal(err)
		}
		return out
	}
	if got := keys(); len(got) != 0 {
		t.Errorf("before any write: %v", got)
	}
	for _, k := range []string{"abcdef.jpg", "cdefgh.jpg"} {
		if err := d.Put(ctx, k, []byte(k)); err != nil {
			t.Fatal(err)
		}
	}
	// A write in progress is not a file yet: collected, it would fail.
	if err := os.WriteFile(filepath.Join(d.Root, "ab", "abcxyz.jpg.1.part"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := keys(); !slices.Equal(got, []string{"abcdef.jpg", "cdefgh.jpg"}) {
		t.Errorf("stored %v", got)
	}
	if b, err := d.Get(ctx, "abcdef.jpg"); err != nil || string(b) != "abcdef.jpg" {
		t.Errorf("get = %q, %v", b, err)
	}
	for range 2 { // deleting what is gone is not an error
		if err := d.Delete(ctx, "abcdef.jpg"); err != nil {
			t.Error(err)
		}
	}
	if got := keys(); !slices.Equal(got, []string{"cdefgh.jpg"}) {
		t.Errorf("after a deletion: %v", got)
	}
}

// Garbage collection spares a young file. Stored again, one is young again: the
// render that names it has not committed yet.
func TestPuttingAKeyAgainRefreshesIt(t *testing.T) {
	d := Dir{Root: t.TempDir()}
	old := time.Now().Add(-48 * time.Hour)
	if err := d.Put(t.Context(), "abcdef.jpg", []byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(filepath.Join(d.Root, "ab", "abcdef.jpg"), old, old); err != nil {
		t.Fatal(err)
	}
	if err := d.Put(t.Context(), "abcdef.jpg", []byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := d.List(t.Context(), func(_ string, written time.Time) error {
		if time.Since(written) > time.Hour {
			t.Errorf("written %s", written)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// Services showing the same default page share a key, and are rendered at the
// same time: two writes of one file must not trip over each other.
func TestDirTakesTheSameKeyAtOnce(t *testing.T) {
	d := Dir{Root: t.TempDir()}
	data := bytes.Repeat([]byte("x"), 1<<20)
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			for range 10 {
				if err := d.Put(t.Context(), "abcdef.jpg", data); err != nil {
					t.Error(err)
				}
				if b, err := d.Get(t.Context(), "abcdef.jpg"); err != nil || len(b) != len(data) {
					t.Errorf("read %d bytes of %d: %v", len(b), len(data), err)
				}
			}
		})
	}
	wg.Wait()
	n := 0
	if err := filepath.WalkDir(d.Root, func(_ string, e fs.DirEntry, err error) error {
		if err == nil && !e.IsDir() {
			n++
		}
		return err
	}); err != nil || n != 1 {
		t.Errorf("%d files left, %v: want the one written", n, err)
	}
}
