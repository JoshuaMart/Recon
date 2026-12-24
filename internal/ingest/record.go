package ingest

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/google/uuid"

	"github.com/JoshuaMart/recon/internal/inventory"
	"github.com/JoshuaMart/recon/internal/lifecycle"
)

// observe writes an observation, with the change it makes, and reports whether
// it differs from a previous one.
func (g *ingester) observe(ctx context.Context, id uuid.UUID, layer, outcome string, data any) (changed bool, err error) {
	g.sum.ObsSubmitted++
	res, err := g.w.Observe(ctx, id, layer, outcome, data, g.in.Report.Run.Version)
	if err != nil {
		return false, err
	}
	if !res.Inserted {
		return false, nil
	}
	g.sum.ObsWritten++
	if res.Before == nil {
		return false, nil
	}
	return true, g.recordChange(ctx, id, layer, res.Before, data)
}

// recordChange writes the change between two successive observations of a
// layer.
func (g *ingester) recordChange(ctx context.Context, id uuid.UUID, layer string, before json.RawMessage, after any) error {
	if tcp, ok := after.(TCPData); ok {
		var old TCPData
		if err := json.Unmarshal(before, &old); err != nil {
			return err
		}
		return g.portChanges(ctx, id, old, tcp)
	}
	kind := "http_changed"
	if layer == "dns" {
		kind = "dns_changed"
	}
	g.sum.Changes++
	return g.w.Change(ctx, id, kind, layer, before, after)
}

// portChanges writes one change per port, so it can be filtered on. A port that
// only became unseen, or is seen again, did not change.
func (g *ingester) portChanges(ctx context.Context, id uuid.UUID, before, after TCPData) error {
	was := slices.Concat(before.OpenPorts, before.UnseenPorts)
	is := slices.Concat(after.OpenPorts, after.UnseenPorts)
	for _, p := range is {
		if slices.Contains(was, p) {
			continue
		}
		g.sum.Changes++
		if err := g.w.Change(ctx, id, "port_opened", "tcp", nil, map[string]any{"port": p}); err != nil {
			return err
		}
	}
	for _, p := range was {
		if slices.Contains(is, p) {
			continue
		}
		g.sum.Changes++
		if err := g.w.Change(ctx, id, "port_closed", "tcp", map[string]any{"port": p}, nil); err != nil {
			return err
		}
	}
	return nil
}

// settle ends the pass on one asset, and returns the state it leaves it in.
func (g *ingester) settle(ctx context.Context, id uuid.UUID, kind string, outcomes map[string]string, isNew bool) (after string, err error) {
	before, after, err := g.w.Settle(ctx, inventory.Settle{
		ID: id, Kind: kind, Outcomes: outcomes, Verify: g.in.verify(), Stage: g.in.Run.Stage, New: isNew,
	})
	if err != nil {
		return "", err
	}
	g.counted(before, after)
	return after, nil
}

// counted adds a lifecycle move to the summary.
func (g *ingester) counted(before, after string) {
	if before == after {
		return
	}
	g.sum.Transitions++
	g.sum.Changes++
	if after == lifecycle.Active {
		g.sum.Promoted++
	}
}

// optional is nil for a zero value: the column stays empty.
func optional[T comparable](v T) *T {
	var zero T
	if v == zero {
		return nil
	}
	return &v
}
