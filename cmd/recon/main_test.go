package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/JoshuaMart/recon/internal/version"
)

// The image has no shell and its probe no configuration: both run without one.
func TestVersionAndHealthcheckNeedNoConfiguration(t *testing.T) {
	t.Setenv("RECON_API_KEY", "")
	var out strings.Builder
	if err := run(t.Context(), []string{"version"}, &out); err != nil || out.String() != version.Version+"\n" {
		t.Errorf("version = %q, %v", out.String(), err)
	}

	code := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) }))
	if err := run(t.Context(), []string{"healthcheck", "-url", srv.URL}, &out); err != nil {
		t.Errorf("healthy = %v", err)
	}
	code = http.StatusServiceUnavailable
	if err := run(t.Context(), []string{"healthcheck", "-url", srv.URL}, &out); err == nil || !strings.Contains(err.Error(), "503") {
		t.Errorf("the database is down = %v, want the 503", err)
	}
	srv.Close()
	if err := run(t.Context(), []string{"healthcheck", "-url", srv.URL}, &out); err == nil {
		t.Error("nothing listens, and the probe passes")
	}
}

func TestAWrongCommandLineIsRefused(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{nil, "usage:"},
		{[]string{"server"}, `unknown command "server"`},
		{[]string{"serve", "-config", "/absent.yml"}, "/absent.yml"},
	} {
		if err := run(t.Context(), tc.args, &strings.Builder{}); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("recon %v = %v, want %s", tc.args, err, tc.want)
		}
	}
}
