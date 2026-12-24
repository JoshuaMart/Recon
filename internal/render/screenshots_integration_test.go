//go:build integration

package render

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"testing"
	"time"
)

// Past the cap the oldest look goes, its row first and its files at the next
// collection.
func TestOnlyTheLastLooksAreKept(t *testing.T) {
	ctx := context.Background()
	f := setup(t)
	f.Writer.Settings.Keep = 2
	id := f.service(t, "a.example.com", 0)
	var stored []string // the image of each look, oldest first
	for _, side := range []string{"left", "top", "right"} {
		f.scanner.answers(with(page(), look(t, side)), nil)
		f.pass(t)
		last, err := f.st.Q.LastScreenshot(ctx, id)
		if err != nil || !last.TakenAt.Equal(f.t) {
			t.Fatalf("the %s look was not kept: %+v, %v", side, last, err)
		}
		stored = append(stored, last.Key)
		f.after(t, periodic)
	}
	shots, err := f.st.Q.ListScreenshots(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	var kept []string
	for _, s := range shots {
		kept = append(kept, s.Key)
	}
	if want := []string{stored[2], stored[1]}; !slices.Equal(kept, want) {
		t.Fatalf("kept %v, want the last two %v", kept, want)
	}

	if n, err := CollectGarbage(ctx, f.st.Q, f.files, time.Now().Add(2*gcGrace)); err != nil || n != 2 {
		t.Errorf("collected %d files, %v: want the image and the thumbnail of the oldest", n, err)
	}
	if _, err := f.files.Get(ctx, stored[0]); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the oldest image: %v, want it gone", err)
	}
	for _, s := range shots {
		for _, key := range []string{s.Key, s.ThumbKey} {
			if _, err := f.files.Get(ctx, key); err != nil {
				t.Errorf("a named file was collected: %v", err)
			}
		}
	}
}

// A render writes its files before the row that names them: a young file
// without a row may be about to get one.
func TestAYoungFileIsNotCollected(t *testing.T) {
	ctx := context.Background()
	f := setup(t)
	if err := f.files.Put(ctx, "deadbeef.jpg", []byte("orphan")); err != nil {
		t.Fatal(err)
	}
	if n, err := CollectGarbage(ctx, f.st.Q, f.files, time.Now().Add(gcGrace/2)); err != nil || n != 0 {
		t.Errorf("within the grace period: collected %d, %v", n, err)
	}
	if n, err := CollectGarbage(ctx, f.st.Q, f.files, time.Now().Add(2*gcGrace)); err != nil || n != 1 {
		t.Errorf("after it: collected %d, %v", n, err)
	}
}

// Services showing the same default page share its files.
func TestTwoServicesWithOneLookShareItsFiles(t *testing.T) {
	f := setup(t)
	f.service(t, "a.example.com", 0)
	f.service(t, "b.example.com", 0)
	f.scanner.answers(with(page(), look(t, "left")), nil)
	f.pass(t)
	files := 0
	if err := f.files.List(context.Background(), func(string, time.Time) error { files++; return nil }); err != nil {
		t.Fatal(err)
	}
	if n := f.count(t, `SELECT count(*) FROM screenshot`); n != 2 || files != 2 {
		t.Errorf("%d rows and %d files, want a row each, and one image with its thumbnail", n, files)
	}
}
