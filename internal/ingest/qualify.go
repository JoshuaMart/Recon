package ingest

import (
	"slices"

	"github.com/JoshuaMart/recon/internal/lifecycle"
)

// wildcardZonesCapped is the degraded code of a run that left zones unchecked
// for a wildcard record.
const wildcardZonesCapped = "wildcard_zones_capped"

// doubtsAbsence says whether the run's nxdomain prove nothing: a resolver pool
// that was not validated can hijack them. A zone left unchecked for a wildcard
// can only pass a name that does not exist for a live one, so it casts no doubt
// here. A code this version does not know does.
func (r RunMeta) doubtsAbsence() bool {
	return slices.ContainsFunc(r.Degraded, func(code string) bool { return code != wildcardZonesCapped })
}

// qualifyDNS derives a host's dns outcome and current dns_state. observe is
// false for a host the resolve stage never reached: silence is not a
// measurement, so it writes nothing.
func qualifyDNS(h Host, doubtful bool) (outcome, state string, observe bool) {
	switch h.Status {
	case "live":
		return lifecycle.OK, "resolving", true
	case "wildcard":
		// The name answers only with the zone's wildcard: nothing proves it
		// exists, so it promotes nothing.
		return lifecycle.Error, "wildcard", true
	case "dead":
		switch h.Reason {
		case "nxdomain":
			if doubtful {
				return lifecycle.Error, "nxdomain", true
			}
			return lifecycle.Fail, "nxdomain", true
		case "no_answer":
			// The name exists without an address: a mail-only host is not dead.
			return lifecycle.OK, "nodata", true
		}
		return lifecycle.Error, "unknown", true
	case "discovered":
		// FastRecon keeps a host whose resolver failed (SERVFAIL, REFUSED)
		// discovered: a resolution fault, not an existence fault.
		if h.Reason == "resolver_error" {
			return lifecycle.Error, "unknown", true
		}
	}
	return "", "", false
}

// qualifyTCP derives a host's tcp outcome from what the sweep attempted. A run
// cut short by its deadline did not try every port, and does not say on which
// hosts: its refusals close nothing.
func qualifyTCP(d TCPData, cut bool) (outcome, state string) {
	switch {
	case d.Open > 0:
		return lifecycle.OK, "open"
	case !cut && d.Scanned > 0 && d.Refused == d.Scanned:
		// Every port refused: the host answers and nothing listens.
		return lifecycle.Fail, "closed"
	case d.Filtered > 0:
		// Timeouts are indistinguishable from filtering or a ban.
		return lifecycle.Error, "filtered"
	}
	return lifecycle.Error, "unknown"
}
