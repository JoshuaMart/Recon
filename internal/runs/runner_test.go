package runs

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

func fakeServe(t *testing.T, h http.HandlerFunc) *Serve {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return NewServe(srv.URL+"/", "serve-token", time.Minute)
}

func TestServePostsTheRequestAndReturnsTheReport(t *testing.T) {
	want := Request{Targets: []string{"a.example.com"}, Exclude: []string{"admin.example.com"}, Stages: "resolve", Ports: "80,443", FirstPorts: "80", Timeout: "30m"}
	s := fakeServe(t, func(w http.ResponseWriter, r *http.Request) {
		var got Request
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil || r.Method != http.MethodPost || r.URL.Path != "/run" ||
			r.Header.Get("Authorization") != "Bearer serve-token" || !reflect.DeepEqual(got, want) {
			t.Errorf("%s %s, authorization %q, %+v %v", r.Method, r.URL.Path, r.Header.Get("Authorization"), got, err)
		}
		_, _ = w.Write([]byte(`{"hosts":[]}`))
	})
	if raw, err := s.Run(context.Background(), want); err != nil || string(raw) != `{"hosts":[]}` {
		t.Errorf("run = %s %v", raw, err)
	}
}

// Busy puts the run back in the queue, anything else ends it: taking one for
// the other loses a run, or sends the same one for ever.
func TestServeTellsBusyFromFailed(t *testing.T) {
	for _, tc := range []struct {
		status     int
		body, want string
	}{
		{http.StatusTooManyRequests, `{"error":"no free instance"}`, ErrBusy.Error()},
		{http.StatusBadRequest, `{"error":"no such stage"}`, "run rejected: no such stage"},
		{http.StatusUnauthorized, `{"error":"bad token"}`, "fastrecon: 401 Unauthorized: bad token"},
		{http.StatusBadGateway, "<h1>Bad gateway</h1>\n", "fastrecon: 502 Bad Gateway: <h1>Bad gateway</h1>"},
		{http.StatusInternalServerError, strings.Repeat("x", 5000), "fastrecon: 500 Internal Server Error: " + strings.Repeat("x", 300)},
	} {
		s := fakeServe(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(tc.status)
			_, _ = w.Write([]byte(tc.body))
		})
		raw, err := s.Run(context.Background(), Request{})
		if err == nil || err.Error() != tc.want || raw != nil {
			t.Errorf("%d = %q %v, want %q", tc.status, raw, err, tc.want)
		}
		if busy := errors.Is(err, ErrBusy); busy != (tc.status == http.StatusTooManyRequests) {
			t.Errorf("%d taken as busy: %v", tc.status, busy)
		}
	}
}

// A report is read whole or refused, never cut.
func TestServeRefusesAReportOverTheLimit(t *testing.T) {
	size := 1 << 20
	s := fakeServe(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(make([]byte, size)) })
	s.limit = 1 << 20
	if raw, err := s.Run(context.Background(), Request{}); err != nil || len(raw) != size {
		t.Fatalf("a report at the limit = %d bytes, %v", len(raw), err)
	}
	size++
	if raw, err := s.Run(context.Background(), Request{}); err == nil || !strings.Contains(err.Error(), "larger than 1 MB") || raw != nil {
		t.Errorf("a report over the limit = %d bytes, %v", len(raw), err)
	}
}
