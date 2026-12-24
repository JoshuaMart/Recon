package render

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/JoshuaMart/fingerprinter/model"
	"github.com/google/uuid"

	"github.com/JoshuaMart/recon/internal/fingerprint"
	"github.com/JoshuaMart/recon/internal/inventory"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// technologies replaces the asset's set. With record, it writes one change per
// difference.
func technologies(ctx context.Context, q *sqlcgen.Queries, inv *inventory.Writer, id uuid.UUID, techs []model.Technology, record bool) error {
	old, err := q.ListTech(ctx, id)
	if err != nil {
		return err
	}
	// What is left of it once the render's are taken out is gone.
	before := make(map[string]string, len(old))
	for _, t := range old {
		before[t.Name] = t.VersionRaw
	}
	seen := map[string]bool{}
	for _, t := range techs {
		t.Name, t.Version = strings.TrimSpace(t.Name), strings.TrimSpace(t.Version)
		if t.Name == "" || seen[t.Name] {
			continue
		}
		seen[t.Name] = true
		if err := putTech(ctx, q, id, t); err != nil {
			return err
		}
		was, had := before[t.Name]
		delete(before, t.Name)
		if !record || (had && was == t.Version) {
			continue
		}
		if err := techChange(ctx, inv, id, t.Name, was, had, t.Version); err != nil {
			return err
		}
	}
	for name, was := range before {
		if err := q.DeleteTech(ctx, sqlcgen.DeleteTechParams{AssetID: id, Name: name}); err != nil {
			return err
		}
		if !record {
			continue
		}
		if err := inv.Change(ctx, id, "tech_removed", layer, map[string]string{"name": name, "version": was}, nil); err != nil {
			return err
		}
	}
	return nil
}

func putTech(ctx context.Context, q *sqlcgen.Queries, id uuid.UUID, t model.Technology) error {
	var proof []byte
	if t.Proof != nil {
		var err error
		if proof, err = json.Marshal(t.Proof); err != nil {
			return err
		}
	}
	return q.PutTech(ctx, sqlcgen.PutTechParams{
		AssetID: id, Name: t.Name, Category: t.Category, VersionRaw: t.Version,
		Version: fingerprint.ParseVersion(t.Version), Cpe: optStr(t.CPE), Proof: proof,
	})
}

// techChange records a technology that appeared, or moved from version was.
func techChange(ctx context.Context, inv *inventory.Writer, id uuid.UUID, name, was string, had bool, version string) error {
	if !had {
		return inv.Change(ctx, id, "tech_added", layer, nil, map[string]string{"name": name, "version": version})
	}
	return inv.Change(ctx, id, "tech_version_changed", layer,
		map[string]string{"name": name, "version": was},
		map[string]any{"name": name, "version": version, "precision": fingerprint.Precision(was, version)})
}
