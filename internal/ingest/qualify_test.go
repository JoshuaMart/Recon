package ingest

import (
	"testing"

	"github.com/JoshuaMart/recon/internal/lifecycle"
)

// Only a fail can lead to a death, so each row that is not one says what could
// be mistaken for an absence.
func TestQualifyDNS(t *testing.T) {
	for _, tc := range []struct {
		name           string
		status, reason string
		degraded       bool
		outcome, state string
	}{
		{"it resolves", "live", "", false, lifecycle.OK, "resolving"},
		{"the zone's wildcard proves nothing", "wildcard", "", false, lifecycle.Error, "wildcard"},
		{"the name is gone", "dead", "nxdomain", false, lifecycle.Fail, "nxdomain"},
		{"gone, says a resolver nobody validated", "dead", "nxdomain", true, lifecycle.Error, "nxdomain"},
		{"a name without address exists", "dead", "no_answer", false, lifecycle.OK, "nodata"},
		{"a reason this version does not know", "dead", "refused", false, lifecycle.Error, "unknown"},
		{"the resolver failed, not the name", "discovered", "resolver_error", false, lifecycle.Error, "unknown"},
	} {
		outcome, state, observed := qualifyDNS(Host{Status: tc.status, Reason: tc.reason}, tc.degraded)
		if outcome != tc.outcome || state != tc.state || !observed {
			t.Errorf("%s: %s %s, observed %v; want %s %s", tc.name, outcome, state, observed, tc.outcome, tc.state)
		}
	}
	for _, h := range []Host{{Status: "discovered"}, {Status: "zombie"}, {}} {
		if outcome, _, observed := qualifyDNS(h, false); observed || outcome != "" {
			t.Errorf("status %q: outcome %q; what was not measured is not observed", h.Status, outcome)
		}
	}
}

func TestQualifyTCP(t *testing.T) {
	for _, tc := range []struct {
		name           string
		d              TCPData
		cut            bool
		outcome, state string
	}{
		{"one port open among refusals", TCPData{Scanned: 32, Open: 1, Refused: 31}, false, lifecycle.OK, "open"},
		{"every port refused", TCPData{Scanned: 32, Refused: 32}, false, lifecycle.Fail, "closed"},
		{"one timeout among refusals", TCPData{Scanned: 32, Refused: 31, Filtered: 1}, false, lifecycle.Error, "filtered"},
		{"one probe without a result among refusals", TCPData{Scanned: 32, Refused: 31, Unknown: 1}, false, lifecycle.Error, "unknown"},
		{"every port timed out", TCPData{Scanned: 32, Filtered: 32}, false, lifecycle.Error, "filtered"},
		{"nothing was tried", TCPData{}, false, lifecycle.Error, "unknown"},
		{"refused, in a run cut short", TCPData{Scanned: 1, Refused: 1}, true, lifecycle.Error, "unknown"},
		{"open, in a run cut short", TCPData{Scanned: 1, Open: 1}, true, lifecycle.OK, "open"},
	} {
		if outcome, state := qualifyTCP(tc.d, tc.cut); outcome != tc.outcome || state != tc.state {
			t.Errorf("%s: %s %s, want %s %s", tc.name, outcome, state, tc.outcome, tc.state)
		}
	}
}

func TestDeadOrigin(t *testing.T) {
	sigs := []Signature{
		{Name: "status", Statuses: []int{521, 523}},
		{Name: "page", Statuses: []int{404}, Server: "GitHub.com", Title: "Site not found"},
	}
	for _, tc := range []struct {
		name string
		sigs []Signature
		d    HTTPData
		want bool
	}{
		{"a listed status", sigs, HTTPData{StatusCode: 523}, true},
		{"another error", sigs, HTTPData{StatusCode: 502}, false},
		{"every field of a page, in any case", sigs, HTTPData{StatusCode: 404, Server: "github.com", Title: "SITE NOT FOUND · Pages"}, true},
		{"the page from another server", sigs, HTTPData{StatusCode: 404, Server: "nginx", Title: "Site not found"}, false},
		{"another page of that server", sigs, HTTPData{StatusCode: 404, Server: "GitHub.com", Title: "Page not found"}, false},
		{"that page with another status", sigs, HTTPData{StatusCode: 200, Server: "GitHub.com", Title: "Site not found"}, false},
		// It would declare every web service of the inventory dead.
		{"a signature without a criterion", []Signature{{Name: "empty"}}, HTTPData{StatusCode: 200, Title: "Shop"}, false},
	} {
		if got := DeadOrigin(tc.sigs, tc.d); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

// A large perimeter always leaves zones unchecked for a wildcard: were its
// nxdomain doubted for that, every dead name of it would be kept.
func TestOnlySomeDegradedRunsDoubtAnAbsence(t *testing.T) {
	for _, tc := range []struct {
		codes []string
		want  bool
	}{
		{nil, false},
		{[]string{"wildcard_zones_capped"}, false},
		{[]string{"resolvers_unvalidated"}, true},
		{[]string{"wildcard_zones_capped", "resolvers_unvalidated"}, true},
		{[]string{"a_code_from_later"}, true},
	} {
		if got := (RunMeta{Degraded: tc.codes}).doubtsAbsence(); got != tc.want {
			t.Errorf("%v: doubted %v, want %v", tc.codes, got, tc.want)
		}
	}
}
