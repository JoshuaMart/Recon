package ingest

import (
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/JoshuaMart/recon/internal/inventory"
	"github.com/JoshuaMart/recon/internal/lifecycle"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// maxTrustedPorts is how many ports a host may have open and still be believed
// on each. Beyond it something in front accepts every connection, a firewall or
// a proxy, and an open port is a service only if it answers over HTTP. The tcp
// observation keeps the full list.
const maxTrustedPorts = 12

// services handles the ports of a host whose sweep ran: open ports become or
// confirm services, and in a verification a known service whose port is gone
// is measured as such.
func (g *ingester) services(ctx context.Context, host hostSeen, ports []Port, tcp TCPData) error {
	answers := map[int]*HTTP{}
	for _, p := range ports {
		if p.State == "open" {
			answers[p.Port] = p.HTTP
		}
	}
	open := tcp.OpenPorts
	if len(open) > maxTrustedPorts {
		var err error
		if open, err = g.trusted(ctx, host.id, open, answers); err != nil {
			return err
		}
		g.sum.TooManyPorts++
		g.in.Log.WarnContext(ctx, "too many open ports, the silent ones are not taken for services",
			"host", host.name, "open", len(tcp.OpenPorts), "kept", len(open))
	}
	for _, port := range open {
		if err := g.service(ctx, host, port, answers[port]); err != nil {
			return err
		}
	}
	if !g.in.verify() {
		return nil
	}
	return g.missing(ctx, host.id, tcp)
}

// trusted keeps, of the ports of a host that accepts everything, those that
// answered over HTTP and those of a service already there: it is measured as on
// any host, or it would stay active after its last answer. A dead one is left
// out, since such an open port does not bring it back.
func (g *ingester) trusted(ctx context.Context, hostID uuid.UUID, open []int, answers map[int]*HTTP) ([]int, error) {
	known, err := g.w.Q.ListChildServices(ctx, &hostID)
	if err != nil {
		return nil, err
	}
	alive := map[int]bool{}
	for _, s := range known {
		if s.Port != nil && s.Lifecycle != lifecycle.Inactive && s.Lifecycle != lifecycle.Archived {
			alive[int(*s.Port)] = true
		}
	}
	var kept []int
	for _, port := range open {
		if answers[port] != nil || alive[port] {
			kept = append(kept, port)
		}
	}
	return kept, nil
}

// missing measures the known services whose port the sweep did not find open.
func (g *ingester) missing(ctx context.Context, hostID uuid.UUID, tcp TCPData) error {
	known, err := g.w.Q.ListChildServices(ctx, &hostID)
	if err != nil {
		return err
	}
	// Refusals are counted per host: only a sweep where every port that is not
	// open was refused says that a given port was, and only for a port it
	// tried. A CDN address is swept on 80 and 443 alone, and a run cut short
	// does not say what it left out.
	outcome, data := lifecycle.Error, map[string]any{"port": "not_seen"}
	if !g.in.Report.Run.TruncatedByTimeout && tcp.Filtered == 0 && tcp.Unknown == 0 && tcp.Refused == tcp.Scanned-tcp.Open {
		outcome, data = lifecycle.Fail, map[string]any{"port": "refused"}
	}
	swept := tcp.swept(g.in.Ports)
	for _, s := range known {
		if s.Port == nil || slices.Contains(tcp.OpenPorts, int(*s.Port)) || !slices.Contains(swept, int(*s.Port)) {
			continue
		}
		if _, err := g.observe(ctx, s.ID, "http", outcome, data); err != nil {
			return err
		}
		if _, err := g.settle(ctx, s.ID, inventory.KindService, map[string]string{"http": outcome}, false); err != nil {
			return err
		}
		if err := g.recheck(ctx, hostID, s.ID, outcome); err != nil {
			return err
		}
	}
	return nil
}

// service derives or confirms the service behind an open port. Its host is the
// host of the observed asset, never a field of the payload, so a scanner given
// A cannot manufacture services on B.
func (g *ingester) service(ctx context.Context, host hostSeen, port int, answer *HTTP) error {
	state, scheme := lifecycle.Candidate, ""
	if answer != nil {
		state, scheme = lifecycle.Active, strings.ToLower(answer.Scheme)
	}
	svc, err := g.w.Upsert(ctx, inventory.Asset{
		Kind: inventory.KindService, Key: inventory.ServiceKey(host.name, port),
		Host: host.name, Port: port, Scheme: scheme, Parent: &host.id, Source: "fastrecon",
		Lifecycle: state, Sighting: true,
		Path: []map[string]any{{"step": "port_open", "run": g.in.Run.ID, "port": port}},
	})
	if err != nil {
		return err
	}
	if svc.New {
		g.sum.ServicesCreated++
	}
	if answer == nil {
		return g.noHTTP(ctx, svc)
	}
	return g.answered(ctx, host, svc, normalizeHTTP(answer))
}

// noHTTP records an open port that speaks no HTTP, a database or a broker:
// nothing conclusive about a web service, and the same answer every time so it
// deduplicates.
func (g *ingester) noHTTP(ctx context.Context, svc inventory.Written) error {
	if _, err := g.observe(ctx, svc.ID, "http", lifecycle.Error, map[string]any{"http": "no_answer"}); err != nil {
		return err
	}
	after, err := g.settle(ctx, svc.ID, inventory.KindService, map[string]string{"http": lifecycle.Error}, svc.New)
	if err != nil {
		return err
	}
	if after != lifecycle.Inactive && after != lifecycle.Archived {
		return nil
	}
	// It died with its host, and its port is open again: known, and not
	// confirmed to be a web service, as on the first day.
	if err := g.w.SetLifecycle(ctx, svc.ID, lifecycle.Candidate); err != nil {
		return err
	}
	g.counted(after, lifecycle.Candidate)
	return nil
}

// answered records an HTTP answer, and has the browser look again when it is
// the first one or differs from the last.
func (g *ingester) answered(ctx context.Context, host hostSeen, svc inventory.Written, d HTTPData) error {
	outcome, httpState := lifecycle.OK, "responding"
	if DeadOrigin(g.in.Signatures, d) {
		outcome, httpState = lifecycle.Fail, "dead_origin"
	}
	prev, err := g.w.Q.GetAssetCurrent(ctx, svc.ID)
	if err != nil {
		return err
	}
	changed, err := g.observe(ctx, svc.ID, "http", outcome, d)
	if err != nil {
		return err
	}
	if _, err := g.settle(ctx, svc.ID, inventory.KindService, map[string]string{"http": outcome}, svc.New); err != nil {
		return err
	}
	if err := g.recheck(ctx, host.id, svc.ID, outcome); err != nil {
		return err
	}
	var certNames []string
	if d.TLS != nil {
		certNames = d.TLS.SANs
	}
	if err := g.w.Q.SetHTTPCurrent(ctx, sqlcgen.SetHTTPCurrentParams{
		AssetID: svc.ID, HttpState: &httpState, Title: optional(d.Title), Server: optional(d.Server),
		StatusCode: optional(int32(d.StatusCode)), //nolint:gosec // an HTTP status code
		FinalUrl:   optional(d.FinalURL), Scheme: optional(d.Scheme), Ips: host.ips, Cdn: host.cdn,
		Asn: optional(int64(host.network.ASN)), AsnOrg: optional(host.network.ASOrg), Country: optional(host.network.Country),
		CertNames: certNames,
	}); err != nil {
		return err
	}
	if prev.HttpState != nil && !changed {
		return nil
	}
	return g.triggerRender(ctx, svc.ID)
}

// recheck brings the host's next full forward while a service of a verified
// host is failing, until its death is confirmed.
func (g *ingester) recheck(ctx context.Context, hostID, serviceID uuid.UUID, outcome string) error {
	if outcome != lifecycle.Fail || !g.in.verify() {
		return nil
	}
	cur, err := g.w.Q.GetAssetCurrent(ctx, serviceID)
	if err != nil || cur.Lifecycle != lifecycle.Flapping {
		return err
	}
	layers, err := g.w.Q.GetLayers(ctx, serviceID)
	if err != nil {
		return err
	}
	for _, l := range layers {
		if l.Layer == "http" {
			return g.w.Recheck(ctx, hostID, int(l.InformativeFailures))
		}
	}
	return nil
}

// triggerRender makes a web service and the URLs declared on it due for a
// render, at normal priority. It runs once the HTTP state is written: the
// queries check it, with the scope and the program's state.
func (g *ingester) triggerRender(ctx context.Context, id uuid.UUID) error {
	services, err := g.w.Q.TriggerRender(ctx, sqlcgen.TriggerRenderParams{AssetID: id, Priority: 1, Now: g.in.Now})
	if err != nil {
		return err
	}
	urls, err := g.w.Q.TriggerChildURLs(ctx, sqlcgen.TriggerChildURLsParams{ServiceID: &id, Priority: 1, Now: g.in.Now})
	if err != nil {
		return err
	}
	g.sum.RendersTriggered += int(services + urls)
	return nil
}
