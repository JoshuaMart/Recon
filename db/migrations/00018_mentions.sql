-- The names a service's certificate is valid for, and a source for the hosts
-- found in them or in a page.

-- +goose Up
ALTER TABLE asset_current ADD COLUMN cert_names text[];

-- Written with each HTTP answer from now on: what is already known would wait
-- for the next one.
UPDATE asset_current c SET cert_names = o.names
FROM (
  SELECT DISTINCT ON (asset_id) asset_id, ARRAY(SELECT jsonb_array_elements_text(data->'tls'->'sans')) AS names
  FROM observation
  WHERE layer = 'http' AND jsonb_typeof(data->'tls'->'sans') = 'array'
  ORDER BY asset_id, observed_at DESC
) o
WHERE o.asset_id = c.asset_id;

ALTER TABLE asset DROP CONSTRAINT asset_discovery_source_check;
ALTER TABLE asset ADD CONSTRAINT asset_discovery_source_check
  CHECK (discovery_source IN ('fastrecon', 'certstream', 'bbot', 'scopesextractor', 'manual', 'mentioned'));

-- +goose Down
UPDATE asset SET discovery_source = 'fastrecon' WHERE discovery_source = 'mentioned';
ALTER TABLE asset DROP CONSTRAINT asset_discovery_source_check;
ALTER TABLE asset ADD CONSTRAINT asset_discovery_source_check
  CHECK (discovery_source IN ('fastrecon', 'certstream', 'bbot', 'scopesextractor', 'manual'));
ALTER TABLE asset_current DROP COLUMN cert_names;
