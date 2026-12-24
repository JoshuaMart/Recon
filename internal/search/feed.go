package search

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ChangeKinds are the kinds of change, as the change table writes them.
var ChangeKinds = []string{
	"new_asset", "lifecycle_changed", "scope_changed", "dns_changed", "port_opened", "port_closed",
	"http_changed", "tech_added", "tech_removed", "tech_version_changed", "render_changed",
}

// changeField is the feed's own field: the kind of the change itself.
var changeField = Field{
	Name: "change", Kind: KEnum, column: "ch.kind", Values: ChangeKinds,
	Doc: "the kind of change, in the changes feed", Example: "change:port_opened,tech_version_changed",
}

// FeedRequest is a read of the changes feed.
type FeedRequest struct {
	Query string
	// Unseen keeps the changes newer than their asset's seen_at, ignored
	// assets left out.
	Unseen bool
	Run    *uuid.UUID
	Cursor string
	Limit  int
	Now    time.Time
}

// FeedRow is one change and the asset it happened to.
type FeedRow struct {
	ID        int64           `json:"id"`
	AssetID   uuid.UUID       `json:"asset_id"`
	ProgramID uuid.UUID       `json:"program_id"`
	Program   string          `json:"program"`
	AssetKind string          `json:"asset_kind"`
	AssetKey  string          `json:"asset_key"`
	Kind      string          `json:"kind"`
	Layer     *string         `json:"layer"`
	Before    json.RawMessage `json:"before"`
	After     json.RawMessage `json:"after"`
	RunID     *uuid.UUID      `json:"run_id"`
	At        time.Time       `json:"at"`
	Unseen    bool            `json:"unseen"`
}

// FeedPage is a page of the feed.
type FeedPage struct {
	Query   string    `json:"query"`
	Changes []FeedRow `json:"changes"`
	Next    string    `json:"next,omitempty"`
}

const unseen = `ch.at > COALESCE(tr.seen_at, '-infinity') AND COALESCE(tr.state, 'new') <> 'ignored'`

const feedFrom = From + `
JOIN change ch ON ch.asset_id = ac.asset_id`

// feedWhere is the condition of a feed read, refused as a search is.
func feedWhere(ctx context.Context, db Querier, req FeedRequest) (Node, Compiled, error) {
	n, err := Parse(req.Query)
	if err != nil {
		return nil, Compiled{}, err
	}
	c, err := compile(n, req.Now, true)
	if err != nil {
		return nil, Compiled{}, err
	}
	if req.Unseen {
		c.Where = "(" + c.Where + ") AND " + unseen
	}
	if req.Run != nil {
		c.Where = "(" + c.Where + ") AND ch.run_id = " + c.Args.Bind(*req.Run)
	}
	return n, c, checkRegexes(ctx, db, n)
}

// Feed reads a page of changes, newest first.
func Feed(ctx context.Context, db Querier, req FeedRequest) (FeedPage, error) {
	req.Limit = pageLimit(req.Limit)
	n, c, err := feedWhere(ctx, db, req)
	if err != nil {
		return FeedPage{}, err
	}
	page := FeedPage{Query: text(n), Changes: []FeedRow{}}
	after := ""
	if req.Cursor != "" {
		at, id, err := decodeCursor(feedCursor, req.Cursor, changeID)
		if err != nil {
			return FeedPage{}, err
		}
		after = " AND (ch.at, ch.id) < (" + c.Args.Bind(at) + ", " + c.Args.Bind(id) + ")"
	}
	sql := `SELECT ch.id, ac.asset_id, ac.program_id, p.name, ac.kind, ac.key, ch.kind, ch.layer,
  ch.before, ch.after, ch.run_id, ch.at, ` + unseen + `
FROM ` + feedFrom + ` WHERE ` + c.Where + after + ` ORDER BY ch.at DESC, ch.id DESC LIMIT ` + c.Args.Bind(req.Limit+1)
	rows, err := db.Query(ctx, sql, c.Args...)
	if err != nil {
		return FeedPage{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var r FeedRow
		if err := rows.Scan(&r.ID, &r.AssetID, &r.ProgramID, &r.Program, &r.AssetKind, &r.AssetKey, &r.Kind, &r.Layer,
			&r.Before, &r.After, &r.RunID, &r.At, &r.Unseen); err != nil {
			return FeedPage{}, err
		}
		page.Changes = append(page.Changes, r)
	}
	if err := rows.Err(); err != nil {
		return FeedPage{}, err
	}
	if len(page.Changes) > req.Limit {
		page.Changes = page.Changes[:req.Limit]
		last := page.Changes[req.Limit-1]
		page.Next = encodeCursor(feedCursor, last.At, strconv.FormatInt(last.ID, 10))
	}
	return page, nil
}

func changeID(s string) (int64, error) { return strconv.ParseInt(s, 10, 64) }

// MaxUnseen is where the unseen count stops counting: past it, the navigation
// says "1000+".
const MaxUnseen = 1000

// UnseenCount counts the unseen changes, up to MaxUnseen.
func UnseenCount(ctx context.Context, db Querier) (int, error) {
	rows, err := db.Query(ctx, `SELECT count(*)::int FROM (SELECT 1 FROM `+feedFrom+` WHERE `+unseen+` LIMIT $1) u`, MaxUnseen)
	if err != nil {
		return 0, err
	}
	return pgx.CollectExactlyOneRow(rows, pgx.RowTo[int])
}

// MarkSeen marks as seen the assets behind the unseen changes a read shows, as
// opening each would, and returns how many assets that was.
func MarkSeen(ctx context.Context, db Querier, req FeedRequest) (int, error) {
	req.Unseen = true
	_, c, err := feedWhere(ctx, db, req)
	if err != nil {
		return 0, err
	}
	sql := `WITH t AS (SELECT DISTINCT ac.asset_id FROM ` + feedFrom + ` WHERE ` + c.Where + `)
INSERT INTO triage (asset_id, state, seen_at) SELECT asset_id, 'seen', ` + c.Args.Bind(req.Now) + `::timestamptz FROM t
ON CONFLICT (asset_id) DO UPDATE SET seen_at = EXCLUDED.seen_at,
  state = CASE WHEN triage.state = 'new' THEN 'seen' ELSE triage.state END
RETURNING asset_id`
	rows, err := db.Query(ctx, sql, c.Args...)
	if err != nil {
		return 0, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	return len(ids), err
}
