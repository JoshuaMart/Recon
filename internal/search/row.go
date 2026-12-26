package search

import (
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Row is one result.
type Row struct {
	AssetID    uuid.UUID `json:"asset_id"`
	ProgramID  uuid.UUID `json:"program_id"`
	Program    string    `json:"program"`
	Kind       string    `json:"kind"`
	Key        string    `json:"key"`
	Host       string    `json:"host"`
	Port       *int32    `json:"port"`
	Scheme     *string   `json:"scheme"`
	Scope      string    `json:"scope"`
	Lifecycle  string    `json:"lifecycle"`
	StatusCode *int32    `json:"status_code"`
	Title      *string   `json:"title"`
	// The answer shown: the browser's, or the probe's until a render.
	PageStatus   *int32     `json:"page_status"`
	PageTitle    *string    `json:"page_title"`
	Server       *string    `json:"server"`
	FinalURL     *string    `json:"final_url"`
	CDN          *string    `json:"cdn"`
	WAF          *string    `json:"waf"`
	Country      *string    `json:"country"`
	Technologies []string   `json:"technologies"`
	Thumbnail    *string    `json:"thumbnail"`
	Triage       string     `json:"triage"`
	FirstSeen    time.Time  `json:"first_seen"`
	LastSeen     time.Time  `json:"last_seen"`
	LastChanged  *time.Time `json:"last_changed"`
	// Services are, in the hosts view, the host's matching services. A host is
	// a name or an address.
	Services []string `json:"services,omitempty"`
}

const selectRow = `ac.asset_id, ac.program_id, p.name, ac.kind, ac.key, ac.host, ac.port, ac.scheme,
  ac.scope_status, ac.lifecycle, ac.status_code, ac.title, ac.page_status, ac.page_title, ac.server, ac.final_url, ac.cdn, ac.waf, ac.country,
  COALESCE((SELECT array_agg(t.name || COALESCE('@' || NULLIF(t.version_raw, ''), '') ORDER BY t.name)
            FROM asset_tech t WHERE t.asset_id = ac.asset_id), '{}'),
  (SELECT s.thumb_key FROM screenshot s WHERE s.asset_id = ac.asset_id ORDER BY s.taken_at DESC, s.id DESC LIMIT 1),
  COALESCE(tr.state, 'new'), ac.first_seen, ac.last_seen, ac.last_changed`

// selectLight is selectRow without its correlated subqueries, for exports of
// URLs or hosts that use neither technologies nor thumbnails.
const selectLight = `ac.asset_id, ac.program_id, p.name, ac.kind, ac.key, ac.host, ac.port, ac.scheme,
  ac.scope_status, ac.lifecycle, ac.status_code, ac.title, ac.page_status, ac.page_title, ac.server, ac.final_url, ac.cdn, ac.waf, ac.country,
  '{}'::text[], NULL::text, COALESCE(tr.state, 'new'), ac.first_seen, ac.last_seen, ac.last_changed`

func scanRow(rows pgx.Rows, extra ...any) (Row, error) {
	var r Row
	dest := []any{
		&r.AssetID, &r.ProgramID, &r.Program, &r.Kind, &r.Key, &r.Host, &r.Port, &r.Scheme,
		&r.Scope, &r.Lifecycle, &r.StatusCode, &r.Title, &r.PageStatus, &r.PageTitle, &r.Server, &r.FinalURL, &r.CDN, &r.WAF, &r.Country,
		&r.Technologies, &r.Thumbnail, &r.Triage, &r.FirstSeen, &r.LastSeen, &r.LastChanged,
	}
	err := rows.Scan(append(dest, extra...)...)
	return r, err
}

// URL is a row's web address: a service's root or a declared URL.
func (r Row) URL() string {
	switch r.Kind {
	case "url":
		return r.Key
	case "service":
		if r.Scheme == nil || *r.Scheme == "" {
			return "" // an open port that speaks no HTTP has no web address
		}
		scheme := *r.Scheme
		host := r.Host
		if strings.Contains(host, ":") {
			host = "[" + host + "]"
		}
		if p := r.Port; p != nil && (scheme != "https" || *p != 443) && (scheme != "http" || *p != 80) {
			host += ":" + strconv.Itoa(int(*p))
		}
		return scheme + "://" + host + "/"
	}
	return ""
}
