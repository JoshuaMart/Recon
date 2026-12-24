package ingest

import "github.com/JoshuaMart/recon/internal/lifecycle"

// qualifyDNS derives a host's dns outcome and current dns_state. observe is
// false for a host the resolve stage never reached: silence is not a
// measurement, so it writes nothing.
func qualifyDNS(h Host, degraded bool) (outcome, state string, observe bool) {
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
			// A resolver pool that was not validated can hijack nxdomain, so a
			// degraded run cannot conclude that a name is gone.
			if degraded {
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

// qualifyTCP derives a host's tcp outcome from what the sweep attempted.
func qualifyTCP(d TCPData) (outcome, state string) {
	switch {
	case d.Open > 0:
		return lifecycle.OK, "open"
	case d.Scanned > 0 && d.Refused == d.Scanned:
		// Every port refused: the host answers and nothing listens.
		return lifecycle.Fail, "closed"
	case d.Filtered > 0:
		// Timeouts are indistinguishable from filtering or a ban.
		return lifecycle.Error, "filtered"
	}
	return lifecycle.Error, "unknown"
}
