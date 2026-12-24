package api

import (
	"net"
	"net/http"
	"strings"

	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// renderPriorityHigh is the priority of a render asked for by hand: it passes
// every burst.
const renderPriorityHigh = 2

func (s *server) renderAsset(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	cur, err := s.Store.Q.GetAssetCurrent(r.Context(), id)
	if err != nil {
		s.fail(w, r, orNotFound(err, "id"))
		return
	}
	n, err := s.Store.Q.TriggerRender(r.Context(), sqlcgen.TriggerRenderParams{AssetID: id, Priority: renderPriorityHigh, Now: s.now()})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if n == 0 {
		// A 200 is not always a yes: say why nothing will render, rather than
		// let the caller wait for a render nobody makes.
		p, err := s.Store.Q.GetProgram(r.Context(), cur.ProgramID)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"queued": false, "reason": renderRefusal(cur, p.State)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"queued": true})
}

func renderRefusal(cur sqlcgen.AssetCurrent, programState string) string {
	switch {
	case cur.Kind != "service" && cur.Kind != "url":
		return "only web services and declared URLs are rendered"
	case cur.ScopeStatus != "in_scope":
		return "the asset is " + strings.ReplaceAll(cur.ScopeStatus, "_", " ")
	case cur.Lifecycle == "archived":
		return "the asset is archived"
	case programState != "active":
		return "the program is not active"
	}
	// For a declared URL, the service it is on.
	return "the service has not answered HTTP yet"
}

// probeAsset puts the asset's host first in line for a full. Verification is the
// only prober: with it off, or for a host that gets no due dates, the answer
// says why nothing will happen.
func (s *server) probeAsset(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	a, err := s.Store.Q.GetAsset(r.Context(), id)
	if err != nil {
		s.fail(w, r, orNotFound(err, "id"))
		return
	}
	if !s.Verification {
		writeJSON(w, http.StatusOK, map[string]any{"queued": false, "reason": "verification is disabled"})
		return
	}
	n, err := s.Store.Q.ProbeHostNow(r.Context(), sqlcgen.ProbeHostNowParams{ProgramID: a.ProgramID, Host: a.Host})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if n == 0 {
		reason := "the host is out of scope, archived, or its program is not active"
		if net.ParseIP(a.Host) != nil {
			reason = "only named hosts are verified"
		}
		writeJSON(w, http.StatusOK, map[string]any{"queued": false, "reason": reason})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"queued": true, "host": a.Host})
}
