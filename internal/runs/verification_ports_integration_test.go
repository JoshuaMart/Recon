//go:build integration

package runs_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/JoshuaMart/recon/internal/ingest"
)

// Behind a CDN the sweep tries 80 and 443 only: a service on another port was
// not measured, and must not be killed for it.
func TestUnsweptPortsAreNotRefused(t *testing.T) {
	w := &world{host: func(string) ingest.Host { return live() }}
	f, c := verifyFixture(t, w)
	serviceUp(t, f, c)
	w.answerWith(func(string) ingest.Host {
		h := live()
		h.CDN = []ingest.CDN{{Name: "cloudflare", Type: "cdn", ScanLimited: true}}
		h.Scan = &ingest.Scan{Scanned: 2, Open: 1, Refused: 1}
		h.Ports = []ingest.Port{{Port: 443, Protocol: "tcp", State: "open", HTTP: &ingest.HTTP{Scheme: "https", StatusCode: 200}}}
		return h
	})
	for range 8 {
		if _, svc, _ := pass(t, f, c); svc != "active" {
			t.Fatalf("a service on an unswept port went %s", svc)
		}
	}
}

// What a sweep says nothing of is not closed: ports are lost and found without
// a change when everything times out, or behind a CDN swept on two ports.
func TestPortsAnInconclusiveSweepMissesAreNotClosed(t *testing.T) {
	ctx := context.Background()
	w := &world{host: func(string) ingest.Host { return live() }}
	f, c := verifyFixture(t, w)
	since := time.Time{}
	changes := func() string {
		var out string
		if err := f.st.Pool.QueryRow(ctx, `SELECT COALESCE(string_agg(c.kind || ' ' || (COALESCE(c.before, c.after)->>'port'), ', ' ORDER BY c.at, c.id), '')
			FROM change c JOIN asset a ON a.id = c.asset_id
			WHERE a.key = 'db.example.com' AND c.kind LIKE 'port_%' AND c.at > $1`, since).Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	sweep := func(h func(*ingest.Host)) {
		t.Helper()
		w.answerWith(func(string) ingest.Host { x := live(); h(&x); return x })
		if _, err := f.st.Pool.Exec(ctx, `UPDATE asset_current SET next_full_at = $1 WHERE key = 'db.example.com'`, c.now()); err != nil {
			t.Fatal(err)
		}
		c.set(c.now().Add(time.Minute))
		if err := f.sched.Pass(ctx); err != nil {
			t.Fatal(err)
		}
		waitIdle(t, f)
	}
	up := func(*ingest.Host) {}
	sweep(up)
	since = c.now()
	for range 2 {
		sweep(func(h *ingest.Host) { h.Scan, h.Ports = &ingest.Scan{Scanned: 32, Filtered: 32}, nil })
	}
	sweep(func(h *ingest.Host) {
		h.CDN = []ingest.CDN{{Name: "cloudflare", Type: "cdn", ScanLimited: true}}
		h.Scan = &ingest.Scan{Scanned: 2, Refused: 2}
		h.Ports = nil
	})
	sweep(up)
	if got := changes(); got != "" {
		t.Errorf("ports no sweep could see: %s", got)
	}
	// An answer elsewhere on the host makes a missing port a closed one.
	sweep(func(h *ingest.Host) {
		h.Scan = &ingest.Scan{Scanned: 32, Open: 1, Refused: 31}
		h.Ports = h.Ports[:1]
	})
	sweep(func(h *ingest.Host) { h.Scan, h.Ports = &ingest.Scan{Scanned: 32, Filtered: 32}, nil })
	sweep(up)
	if got := changes(); got != "port_closed 8080, port_opened 8080" {
		t.Errorf("a real closing then opening: %q", got)
	}
}

// The port of a service closes on a host that is well: every other port refused
// says it was refused too, and the host is measured again soon to confirm it. One
// timeout in the sweep, and the refusals may all be other ports'.
func TestAClosedPortTakesItsServiceAlone(t *testing.T) {
	for name, tc := range map[string]struct {
		scan ingest.Scan
		want string
	}{
		"every other port refused": {ingest.Scan{Scanned: 32, Open: 1, Refused: 31}, "inactive"},
		"one timed out":            {ingest.Scan{Scanned: 32, Open: 1, Refused: 30, Filtered: 1}, "active"},
		"one without a result":     {ingest.Scan{Scanned: 32, Open: 1, Refused: 30, Unknown: 1}, "active"},
	} {
		t.Run(name, func(t *testing.T) {
			w := &world{host: func(string) ingest.Host { return live() }}
			f, c := verifyFixture(t, w)
			serviceUp(t, f, c)
			w.answerWith(func(string) ingest.Host {
				h := live()
				h.Scan, h.Ports = &tc.scan, h.Ports[:1]
				return h
			})
			var first, dead time.Time
			svc := ""
			for range 14 {
				var host string
				var at time.Time
				if host, svc, at = pass(t, f, c); host != "active" {
					t.Fatalf("the host answers and went %s", host)
				}
				if svc == "flapping" && first.IsZero() {
					first = at
				}
				if svc == "inactive" {
					dead = at
					break
				}
			}
			if svc != tc.want {
				t.Fatalf("8080 = %s, want %s", svc, tc.want)
			}
			if took := dead.Sub(first); tc.want == "inactive" && (took < 24*time.Hour || took > 40*time.Hour) {
				t.Errorf("confirmed dead after %s, want a little over a day", took)
			}
		})
	}
}

// A firewall that accepts every connection has every port open. Past 12, only
// what answers over HTTP becomes a service, or a site behind it is lost with the
// ports that are not there.
func TestAHostOpenEverywhereKeepsWhatAnswers(t *testing.T) {
	w := &world{host: func(string) ingest.Host { return live() }}
	f, c := verifyFixture(t, w)
	serviceUp(t, f, c)
	known := servicesOf(t, f)

	w.answerWith(openPorts(13, 10000, 10001))
	if s := fullPass(t, f, c); s.TooManyPorts != 1 || s.ServicesCreated != 2 {
		t.Errorf("13 open ports, 2 answering: %+v, want 2 services", s)
	}
	for _, port := range []string{"10000", "10001"} {
		if got := servicesOf(t, f)[port]; got != "active" {
			t.Errorf("%s answers over HTTP and is %q", port, got)
		}
	}
	if got := len(servicesOf(t, f)); got != len(known)+2 {
		t.Errorf("%d services, want the %d known ones and 2 more", got, len(known))
	}

	w.answerWith(openPorts(12))
	if s := fullPass(t, f, c); s.TooManyPorts != 0 || s.ServicesCreated != 10 {
		t.Errorf("12 open ports, none answering: %+v, want the 10 new ones", s)
	}
}

// A known service of such a host is measured as on any other, or it would stay
// active long after its last answer. Dead, it does not come back for a port that
// is open like all the others.
func TestAHostOpenEverywhereStillMeasuresItsServices(t *testing.T) {
	ctx := context.Background()
	w := &world{host: func(string) ingest.Host { return live() }}
	f, c := verifyFixture(t, w)
	serviceUp(t, f, c)
	silent := func(n int) func(string) ingest.Host {
		return func(name string) ingest.Host {
			h := openPorts(n - 2)(name)
			h.Scan.Open = n
			h.Ports = append(h.Ports, ingest.Port{Port: 5432, Protocol: "tcp", State: "open"}, ingest.Port{Port: 8080, Protocol: "tcp", State: "open"})
			return h
		}
	}

	w.answerWith(silent(13))
	fullPass(t, f, c)
	var outcome string
	if err := f.st.Pool.QueryRow(ctx, `SELECT o.outcome FROM observation o JOIN asset a ON a.id = o.asset_id
		WHERE a.key = 'db.example.com:8080/tcp' AND o.layer = 'http' ORDER BY o.observed_at DESC, o.id DESC LIMIT 1`).Scan(&outcome); err != nil {
		t.Fatal(err)
	}
	if outcome != "error" {
		t.Errorf("8080 stopped answering and its last HTTP outcome is %s, want error", outcome)
	}

	if _, err := f.st.Pool.Exec(ctx, `UPDATE asset_current SET lifecycle = 'archived' WHERE key = 'db.example.com:8080/tcp'`); err != nil {
		t.Fatal(err)
	}
	fullPass(t, f, c)
	if svc := serviceState(t, f); svc != "archived" {
		t.Errorf("13 ports open, none answering: the archived 8080 is %s", svc)
	}
	w.answerWith(silent(12))
	fullPass(t, f, c)
	if svc := serviceState(t, f); svc != "candidate" {
		t.Errorf("12 ports open: the archived 8080 is %s, want candidate", svc)
	}
}

// openPorts is a host with n ports open from 10000 on. Only those listed answer
// over HTTP.
func openPorts(n int, answering ...int) func(string) ingest.Host {
	return func(string) ingest.Host {
		h := live()
		h.Scan, h.Ports = &ingest.Scan{Scanned: 100, Open: n, Filtered: 100 - n}, nil
		for p := 10000; p < 10000+n; p++ {
			port := ingest.Port{Port: p, Protocol: "tcp", State: "open"}
			if slices.Contains(answering, p) {
				port.HTTP = &ingest.HTTP{Scheme: "https", StatusCode: 200}
			}
			h.Ports = append(h.Ports, port)
		}
		return h
	}
}

// fullPass makes db.example.com due for a full, runs it and returns its counts.
func fullPass(t *testing.T, f *fixture, c *manualClock) ingest.Summary {
	t.Helper()
	ctx := context.Background()
	if _, err := f.st.Pool.Exec(ctx, `UPDATE asset_current SET next_full_at = $1 WHERE key = 'db.example.com'`, c.now()); err != nil {
		t.Fatal(err)
	}
	c.set(c.now().Add(time.Minute))
	if err := f.sched.Pass(ctx); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, f)
	r := lastVerification(t, f)
	if r.Stage != "full" {
		t.Fatalf("the last run is a %s, want a full", r.Stage)
	}
	return summary(t, r)
}

// servicesOf are the lifecycles of the services of db.example.com, by port.
func servicesOf(t *testing.T, f *fixture) map[string]string {
	t.Helper()
	rows, err := f.st.Pool.Query(context.Background(),
		`SELECT port::text, lifecycle FROM asset_current WHERE kind = 'service' AND host = 'db.example.com'`)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	var port, state string
	if _, err := pgx.ForEachRow(rows, []any{&port, &state}, func() error { out[port] = state; return nil }); err != nil {
		t.Fatal(err)
	}
	return out
}

// A host that answers on nothing but a port found earlier would look silent, and
// that port would never be asked again.
func TestAVerificationAsksFirstForTheKnownPorts(t *testing.T) {
	ctx := context.Background()
	w := &world{host: func(string) ingest.Host { return live() }}
	f, c := verifyFixture(t, w)
	f.sched.Ports, f.sched.FirstPorts = []int{80, 443, 5432, 8080}, []int{443, 80}
	first := func() string {
		t.Helper()
		if _, err := f.st.Pool.Exec(ctx, `UPDATE asset_current SET next_full_at = $1 WHERE key = 'db.example.com'`, c.now()); err != nil {
			t.Fatal(err)
		}
		c.set(c.now().Add(time.Minute))
		if err := f.sched.Pass(ctx); err != nil {
			t.Fatal(err)
		}
		waitIdle(t, f)
		reqs := w.requests()
		last := reqs[len(reqs)-1]
		if last.Stages != "full" || len(last.Targets) != 1 {
			t.Fatalf("request = %+v, want a full of one host", last)
		}
		return last.FirstPorts
	}
	first() // finds 8080, beside the 5432 of the recon
	if got := first(); got != "80,443,5432,8080" {
		t.Errorf("first ports = %q, want the configured ones and 5432, 8080", got)
	}
	// Another host's port is not this one's, an archived service is gone, and a
	// port that is no longer scanned is not asked for.
	if _, err := f.st.Pool.Exec(ctx, `UPDATE asset_current SET lifecycle = 'archived' WHERE key = 'db.example.com:8080/tcp'`); err != nil {
		t.Fatal(err)
	}
	f.sched.Ports = []int{80, 443, 8080}
	w.answerWith(func(string) ingest.Host {
		h := live()
		h.Scan, h.Ports = &ingest.Scan{Scanned: 2, Filtered: 2}, nil
		return h
	})
	if got := first(); got != "80,443" {
		t.Errorf("first ports = %q, want the configured ones alone", got)
	}
	f.sched.FirstPorts = nil
	if got := first(); got != "" {
		t.Errorf("first ports = %q with the first pass off", got)
	}
}

// A run cut short tried a few ports of a host, and its report does not say which:
// one refusal of one is not a host that is closed, nor a service that is gone.
func TestARunCutShortClosesNothing(t *testing.T) {
	ctx := context.Background()
	for name, seen := range map[string]func(*ingest.Host){
		"the only port tried was refused": func(h *ingest.Host) { h.Scan, h.Ports = &ingest.Scan{Scanned: 1, Refused: 1}, nil },
		"another port is open":            func(h *ingest.Host) { h.Scan, h.Ports = &ingest.Scan{Scanned: 1, Open: 1}, h.Ports[:1] },
	} {
		t.Run(name, func(t *testing.T) {
			w := &world{host: func(string) ingest.Host { return live() }}
			f, c := verifyFixture(t, w)
			serviceUp(t, f, c)
			since := c.now()
			w.cut = true
			w.answerWith(func(string) ingest.Host { h := live(); seen(&h); return h })
			for range 12 {
				if host, svc, _ := pass(t, f, c); host != "active" || svc != "active" {
					t.Fatalf("host %s, service %s", host, svc)
				}
			}
			var closed int
			if err := f.st.Pool.QueryRow(ctx, `SELECT count(*) FROM change WHERE kind = 'port_closed' AND at > $1`, since).Scan(&closed); err != nil || closed != 0 {
				t.Errorf("%d ports closed, %v", closed, err)
			}
		})
	}
}
