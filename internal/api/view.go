package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/JoshuaMart/recon/internal/search"
	"github.com/JoshuaMart/recon/internal/store/sqlcgen"
)

// genericPrograms is the number of programs from which a shared value is
// everywhere rather than a link: a CDN script, PHPSESSID.
const genericPrograms = 5

type pivot struct {
	Kind     string `json:"kind"` // favicon, script, cookie
	Value    string `json:"value"`
	Others   int    `json:"others"`
	Programs int    `json:"programs"`
	// Generic is a value that links nothing: everywhere, or nowhere else.
	Generic bool   `json:"generic"`
	Query   string `json:"query"`
}

type techView struct {
	Name     string          `json:"name"`
	Version  string          `json:"version,omitempty"`
	Category string          `json:"category,omitempty"`
	CPE      *string         `json:"cpe,omitempty"`
	Proof    json.RawMessage `json:"proof,omitempty"`
}

type layerView struct {
	Layer          string     `json:"layer"`
	Informative    int32      `json:"informative_failures"`
	NonInformative int32      `json:"non_informative_failures"`
	FirstFailure   *time.Time `json:"first_failure_at"`
	LastOK         *time.Time `json:"last_ok_at"`
	LastChecked    time.Time  `json:"last_checked_at"`
}

func (s *server) getAsset(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	ctx := r.Context()
	q := s.Store.Q
	a, err := q.GetAsset(ctx, id)
	if err != nil {
		s.fail(w, r, orNotFound(err, "id"))
		return
	}
	cur, err := q.GetAssetCurrent(ctx, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	techRows, err := q.ListTech(ctx, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	techs := make([]techView, 0, len(techRows))
	for _, t := range techRows {
		techs = append(techs, techView{Name: t.Name, Version: t.VersionRaw, Category: t.Category, CPE: t.Cpe, Proof: raw(t.Proof)})
	}
	layerRows, err := q.GetLayers(ctx, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	layers := make([]layerView, 0, len(layerRows))
	for _, l := range layerRows {
		layers = append(layers, layerView{l.Layer, l.InformativeFailures, l.NonInformativeFailures, l.FirstFailureAt, l.LastOkAt, l.LastCheckedAt})
	}
	pivots, err := pivots(ctx, q, cur)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	children, err := q.ListChildren(ctx, &id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	tr, err := q.GetTriage(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		tr, err = sqlcgen.Triage{AssetID: id, State: "new", Tags: []string{}}, nil
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"asset": map[string]any{
			"id": a.ID, "program_id": a.ProgramID, "kind": a.Kind, "key": a.Key, "parent_id": a.ParentAssetID,
			"discovery_source": a.DiscoverySource, "lineage": raw(a.DiscoveryPath), "scope": a.ScopeStatus,
			"first_seen": a.FirstSeen, "last_seen": a.LastSeen,
		},
		"current":      currentView{cur, raw(cur.Headers)},
		"technologies": techs,
		"layers":       layers,
		"pivots":       pivots,
		"children":     list(children),
		"triage":       tr,
	})
}

// currentView is the current state with its headers as JSON.
type currentView struct {
	sqlcgen.AssetCurrent
	Headers json.RawMessage `json:"headers"`
}

// pivots are the values of an asset other assets may share.
func pivots(ctx context.Context, q *sqlcgen.Queries, cur sqlcgen.AssetCurrent) ([]pivot, error) {
	out := []pivot{}
	add := func(kind, value string, others, programs int32) {
		out = append(out, pivot{
			Kind: kind, Value: value, Others: int(others), Programs: int(programs),
			Generic: others == 0 || programs >= genericPrograms,
			Query:   search.Term{Field: kind, Values: []search.Value{{Lit: value}}}.String(),
		})
	}
	if cur.FaviconHash != nil {
		c, err := q.PivotFavicon(ctx, sqlcgen.PivotFaviconParams{Self: cur.AssetID, Value: *cur.FaviconHash})
		if err != nil {
			return nil, err
		}
		add("favicon", *cur.FaviconHash, c.Others, c.Programs)
	}
	for _, h := range cur.ScriptHashes {
		c, err := q.PivotScript(ctx, sqlcgen.PivotScriptParams{Self: cur.AssetID, Value: h})
		if err != nil {
			return nil, err
		}
		add("script", h, c.Others, c.Programs)
	}
	for _, n := range cur.CookieNames {
		c, err := q.PivotCookie(ctx, sqlcgen.PivotCookieParams{Self: cur.AssetID, Value: n})
		if err != nil {
			return nil, err
		}
		add("cookie", n, c.Others, c.Programs)
	}
	// The ones that link something first.
	slices.SortStableFunc(out, func(a, b pivot) int {
		if a.Generic != b.Generic {
			if a.Generic {
				return 1
			}
			return -1
		}
		return b.Others - a.Others
	})
	return out, nil
}

func (s *server) assetChanges(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if _, err := s.Store.Q.GetAsset(r.Context(), id); err != nil {
		s.fail(w, r, orNotFound(err, "id"))
		return
	}
	rows, err := s.Store.Q.ListAssetChanges(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, c := range rows {
		out = append(out, map[string]any{
			"kind": c.Kind, "layer": c.Layer, "before": raw(c.Before), "after": raw(c.After), "run_id": c.RunID, "at": c.At,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"changes": out})
}
