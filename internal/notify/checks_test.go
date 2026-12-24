package notify

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHTTPCheckTakesTwoHundredsOnly(t *testing.T) {
	status := http.StatusNoContent
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
	defer srv.Close()
	check := HTTPCheck("FastRecon", srv.URL)
	expect := func(want bool, detail string) {
		t.Helper()
		if ok, got := check.Probe(context.Background()); ok != want || got != detail {
			t.Errorf("%v %q, want %v %q", ok, got, want, detail)
		}
	}
	expect(true, "")
	status = http.StatusServiceUnavailable
	expect(false, "health answered 503")
	srv.Close()
	expect(false, "unreachable")
}

func TestDiskCheckComparesWithItsThreshold(t *testing.T) {
	dir := t.TempDir()
	used, err := DiskUsed(dir)
	if err != nil || used <= 0 || used > 1 {
		t.Fatalf("used = %v, %v, want a share", used, err)
	}
	if ok, detail := DiskCheck("disk", dir, 1).Probe(context.Background()); !ok {
		t.Errorf("under its threshold: %s", detail)
	}
	if ok, detail := DiskCheck("disk", dir, 0).Probe(context.Background()); ok || !strings.Contains(detail, "used, past 0%") {
		t.Errorf("past its threshold: %v %q", ok, detail)
	}
	// A disk that is gone is not a disk with room.
	if ok, detail := DiskCheck("disk", dir+"/gone", 1).Probe(context.Background()); ok || !strings.Contains(detail, "unreadable") {
		t.Errorf("a missing directory: %v %q", ok, detail)
	}
}
