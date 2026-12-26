package ingest

import (
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/JoshuaMart/recon/internal/canon"
	"github.com/JoshuaMart/recon/internal/enrich"
	"github.com/JoshuaMart/recon/internal/inventory"
	"github.com/JoshuaMart/recon/internal/lifecycle"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// hostSeen is the host being ingested, and what its services take from it.
type hostSeen struct {
	id      uuid.UUID
	name    string
	ips     []netip.Addr
	network enrich.Network
	cdn     *string
}

// host ingests one host of the report: its dns and tcp layers, then its
// services.
func (g *ingester) host(ctx context.Context, h Host) error {
	g.sum.Hosts++
	name, err := canon.FQDN(h.Host)
	if err != nil {
		g.sum.Invalid++
		return nil
	}
	if g.seen[name] {
		return nil // listed twice: the first answer stands
	}
	if !g.inPerimeter(name) {
		g.sum.OutsidePerimeter++
		return nil
	}
	g.seen[name] = true

	outcome, dnsState, observed := qualifyDNS(h, g.in.Report.Run.doubtsAbsence())
	if outcome == lifecycle.Fail && !g.in.verify() && !g.held[name] {
		// A source remembers it, and DNS says that it does not exist. Kept, it
		// would be probed for two weeks.
		g.sum.Nonexistent++
		g.sum.Hosts-- // counted apart, or a list of old names reads as a find
		return nil
	}
	asset, err := g.hostAsset(ctx, name, h, outcome == lifecycle.OK)
	if err != nil {
		return err
	}
	if !observed {
		g.sum.NotReached++
		if asset.New || g.in.verify() {
			_, err = g.settle(ctx, asset.ID, inventory.KindFQDN, nil, asset.New)
		}
		return err
	}

	dns := normalizeDNS(h)
	if _, err := g.observe(ctx, asset.ID, "dns", outcome, dns); err != nil {
		return err
	}
	outcomes := map[string]string{"dns": outcome}
	host := hostSeen{id: asset.ID, name: name}
	if host.ips, err = g.addresses(ctx, name, dns.Addresses); err != nil {
		return err
	}
	host.network = g.in.GeoIP.First(host.ips)

	var tcp TCPData
	swept := h.Scan != nil
	if swept {
		if tcp, outcomes["tcp"], err = g.sweep(ctx, host.id, h); err != nil {
			return err
		}
		if len(tcp.CDN) > 0 {
			host.cdn = &tcp.CDN[0]
		}
	}
	if err := g.w.Q.SetDNSCurrent(ctx, sqlcgen.SetDNSCurrentParams{
		AssetID: host.id, DnsState: &dnsState, Ips: host.ips, Cname: dns.CNAME, Swept: swept, Cdn: host.cdn,
		Asn: optional(int64(host.network.ASN)), AsnOrg: optional(host.network.ASOrg), Country: optional(host.network.Country),
	}); err != nil {
		return err
	}
	after, err := g.settle(ctx, host.id, inventory.KindFQDN, outcomes, asset.New)
	if err != nil {
		return err
	}
	// A service has no schedule of its own: it dies with its host, or it would
	// stay active on a name that is gone. Never from a recon, which declares
	// nothing dead: its host is only waiting to be verified.
	if after == lifecycle.Inactive && g.in.verify() {
		if err := g.followHost(ctx, host.id); err != nil {
			return err
		}
	}
	if !swept {
		return nil
	}
	return g.services(ctx, host, h.Ports, tcp)
}

// known is a target's asset: it comes from the inventory, so it exists.
func (g *ingester) known(ctx context.Context, name string) (sqlcgen.GetAssetByKeyRow, error) {
	return g.w.Q.GetAssetByKey(ctx, sqlcgen.GetAssetByKeyParams{
		ProgramID: g.in.Run.ProgramID, Kind: inventory.KindFQDN, Key: name,
	})
}

func (g *ingester) hostAsset(ctx context.Context, name string, h Host, sighting bool) (inventory.Written, error) {
	if g.in.verify() {
		a, err := g.known(ctx, name)
		if err != nil {
			return inventory.Written{}, err
		}
		if sighting {
			if err := g.w.Q.SeeAsset(ctx, sqlcgen.SeeAssetParams{AssetID: a.ID, Now: g.in.Now}); err != nil {
				return inventory.Written{}, err
			}
		}
		return inventory.Written{ID: a.ID, Scope: a.ScopeStatus}, nil
	}
	state := lifecycle.Candidate
	if h.Status == "live" {
		state = lifecycle.Active
	}
	sources := slices.Sorted(slices.Values(h.Sources))
	w, err := g.w.Upsert(ctx, inventory.Asset{
		Kind: inventory.KindFQDN, Key: name, Host: name, Wildcard: g.in.Run.WildcardID,
		Source: "fastrecon", Lifecycle: state, Sighting: sighting,
		Path: []map[string]any{{"step": "enumerated", "run": g.in.Run.ID, "wildcard": g.in.Apex, "sources": sources}},
	})
	if err == nil && w.New {
		g.sum.AssetsCreated++
	}
	return w, err
}

// addresses writes the ip assets a name resolved to. addrs are normalized, so
// they all parse.
func (g *ingester) addresses(ctx context.Context, from string, addrs []string) ([]netip.Addr, error) {
	ips := make([]netip.Addr, 0, len(addrs))
	for _, a := range addrs {
		ip, err := netip.ParseAddr(a)
		if err != nil {
			return nil, err
		}
		ips = append(ips, ip)
		if _, err := g.w.Upsert(ctx, inventory.Asset{
			Kind: inventory.KindIP, Key: a, Host: a, Source: "fastrecon",
			Lifecycle: lifecycle.Active, Sighting: true,
			Path: []map[string]any{{"step": "resolved", "run": g.in.Run.ID, "from": from}},
		}); err != nil {
			return nil, err
		}
	}
	return ips, nil
}

// sweep writes the tcp layer of a host.
func (g *ingester) sweep(ctx context.Context, hostID uuid.UUID, h Host) (d TCPData, outcome string, err error) {
	d = normalizeTCP(h)
	cut := g.in.Report.Run.TruncatedByTimeout
	outcome, state := qualifyTCP(d, cut)
	last, err := g.w.Q.LastData(ctx, sqlcgen.LastDataParams{AssetID: hostID, Layer: "tcp"})
	switch {
	case err == nil:
		var old TCPData
		if err := json.Unmarshal(last, &old); err != nil {
			return d, outcome, err
		}
		d.carryPorts(old, outcome != lifecycle.Error && !cut, d.swept(g.in.Ports))
	case !errors.Is(err, pgx.ErrNoRows):
		return d, outcome, err
	}
	if _, err := g.observe(ctx, hostID, "tcp", outcome, d); err != nil {
		return d, outcome, err
	}
	return d, outcome, g.w.Q.SetTCPCurrent(ctx, sqlcgen.SetTCPCurrentParams{AssetID: hostID, TcpState: &state})
}

// followHost makes a dead host's services inactive with it.
func (g *ingester) followHost(ctx context.Context, hostID uuid.UUID) error {
	children, err := g.w.Q.ListChildServices(ctx, &hostID)
	if err != nil {
		return err
	}
	for _, c := range children {
		cur, err := g.w.Q.GetAssetCurrent(ctx, c.ID)
		if err != nil {
			return err
		}
		if cur.Lifecycle == lifecycle.Inactive || cur.Lifecycle == lifecycle.Archived {
			continue
		}
		if err := g.w.SetLifecycle(ctx, c.ID, lifecycle.Inactive); err != nil {
			return err
		}
		g.counted(cur.Lifecycle, lifecycle.Inactive)
	}
	return nil
}
