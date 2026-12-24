-- +goose Up
-- An AS number goes up to 4294967295: an int kept the ones past 2147483647 as
-- negative numbers.
ALTER TABLE asset_current ALTER COLUMN asn TYPE bigint
  USING CASE WHEN asn < 0 THEN asn::bigint + 4294967296 ELSE asn END;

-- +goose Down
ALTER TABLE asset_current ALTER COLUMN asn TYPE int
  USING (CASE WHEN asn > 2147483647 THEN asn - 4294967296 ELSE asn END)::int;
