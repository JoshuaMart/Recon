-- What the browser got from the service itself, beside what the probe got, and
-- which of the two is shown.

-- +goose Up
ALTER TABLE asset_current ADD COLUMN browser_status int, ADD COLUMN browser_title text;

-- Written with each render from now on: what is already known would wait for the
-- next one, up to render.periodic away. The same rule as fromService in
-- internal/render: the last answer of this host and port that Chrome did not
-- make up itself.
UPDATE asset_current c SET browser_status = o.status, browser_title = o.title
FROM (
  SELECT DISTINCT ON (r.asset_id) r.asset_id, (h.hop->>'status_code')::int AS status, NULLIF(h.hop->>'title', '') AS title
  FROM (
    SELECT DISTINCT ON (asset_id) asset_id, data->'chain' AS chain
    FROM observation WHERE layer = 'fingerprint' AND outcome = 'ok' AND jsonb_typeof(data->'chain') = 'array'
    ORDER BY asset_id, observed_at DESC, id DESC
  ) r
  JOIN asset_current ac ON ac.asset_id = r.asset_id
  CROSS JOIN LATERAL jsonb_array_elements(r.chain) WITH ORDINALITY AS h(hop, n)
  CROSS JOIN LATERAL regexp_match(h.hop->>'url', '^(https?)://(\[[^]]*\]|[^/:?#]*)(?::(\d+))?') AS u(part)
  WHERE (h.hop->>'status_code')::int > 0 AND NOT COALESCE(h.hop->'headers' ? 'non-authoritative-reason', false)
    AND trim(BOTH '[]' FROM lower(u.part[2])) = ac.host
    AND COALESCE(u.part[3]::int, CASE u.part[1] WHEN 'https' THEN 443 ELSE 80 END) = ac.port
  ORDER BY r.asset_id, h.n DESC
) o
WHERE o.asset_id = c.asset_id;

-- What is shown: the browser's answer, or the probe's until there is one. A title
-- goes with its status: the probe's belongs to its own page when they differ.
ALTER TABLE asset_current
  ADD COLUMN page_status int GENERATED ALWAYS AS (COALESCE(browser_status, status_code)) STORED,
  ADD COLUMN page_title text GENERATED ALWAYS AS (
    CASE WHEN browser_status <> status_code THEN browser_title ELSE COALESCE(browser_title, title) END) STORED;

-- +goose Down
ALTER TABLE asset_current DROP COLUMN page_title, DROP COLUMN page_status;
ALTER TABLE asset_current DROP COLUMN browser_title, DROP COLUMN browser_status;
