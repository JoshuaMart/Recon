-- UpsertAsset creates an asset or, when it exists, records the sighting and the
-- scope status in force now. old_scope_status is empty when the asset did not
-- exist as the statement started: created here, or by a transaction this one
-- waited for, which only inserted tells apart.
-- name: UpsertAsset :one
WITH old AS (
  SELECT a.scope_status FROM asset a
  WHERE a.program_id = sqlc.arg(program_id) AND a.kind = sqlc.arg(kind) AND a.key = sqlc.arg(key)
)
INSERT INTO asset (program_id, kind, key, host, port, scheme, parent_asset_id, wildcard_id,
                   discovery_source, discovery_path, scope_status, first_seen, last_seen)
VALUES (sqlc.arg(program_id), sqlc.arg(kind), sqlc.arg(key), sqlc.arg(host), sqlc.narg(port), sqlc.narg(scheme),
        sqlc.narg(parent_asset_id), sqlc.narg(wildcard_id), sqlc.arg(discovery_source), sqlc.arg(discovery_path),
        sqlc.arg(scope_status), sqlc.arg(now)::timestamptz, sqlc.arg(now)::timestamptz)
ON CONFLICT (program_id, kind, key) DO UPDATE
SET last_seen = CASE WHEN sqlc.arg(sighting)::bool THEN GREATEST(asset.last_seen, EXCLUDED.last_seen) ELSE asset.last_seen END,
    scope_status = EXCLUDED.scope_status
RETURNING asset.id, (asset.xmax = 0)::bool AS inserted, COALESCE((SELECT scope_status FROM old), '')::text AS old_scope_status;

-- name: InsertAssetCurrent :exec
INSERT INTO asset_current (asset_id, program_id, kind, key, host, port, scheme, scope_status, lifecycle, first_seen, last_seen, lifecycle_since)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, sqlc.arg(now)::timestamptz, sqlc.arg(now)::timestamptz, sqlc.arg(now)::timestamptz)
ON CONFLICT (asset_id) DO NOTHING;

-- name: GetAssetCurrent :one
SELECT * FROM asset_current WHERE asset_id = $1;

-- name: TouchAssetCurrent :exec
UPDATE asset_current
SET scope_status = $2,
    last_seen = CASE WHEN sqlc.arg(sighting)::bool THEN GREATEST(last_seen, sqlc.arg(now)::timestamptz) ELSE last_seen END
WHERE asset_id = $1;

-- A known host answered a verification, which writes no asset.
-- name: SeeAsset :exec
WITH a AS (UPDATE asset SET last_seen = GREATEST(asset.last_seen, sqlc.arg(now)::timestamptz) WHERE asset.id = $1)
UPDATE asset_current SET last_seen = GREATEST(asset_current.last_seen, sqlc.arg(now)::timestamptz) WHERE asset_id = $1;

-- name: SetLifecycle :exec
UPDATE asset_current
SET lifecycle = $2, lifecycle_since = sqlc.arg(now)::timestamptz, last_changed = sqlc.arg(now)::timestamptz
WHERE asset_id = $1;

-- The CDN is known from the port sweep: a pass without one says nothing of it.
-- name: SetDNSCurrent :exec
UPDATE asset_current
SET dns_state = $2, ips = $3, cname = $4, cdn = CASE WHEN sqlc.arg(swept)::bool THEN sqlc.narg(cdn) ELSE cdn END,
    asn = sqlc.narg(asn), asn_org = sqlc.narg(asn_org), country = sqlc.narg(country)
WHERE asset_id = $1;

-- name: SetTCPCurrent :exec
UPDATE asset_current SET tcp_state = $2 WHERE asset_id = $1;

-- name: SetHTTPCurrent :exec
UPDATE asset_current
SET http_state = $2, status_code = sqlc.narg(status_code), title = sqlc.narg(title), server = sqlc.narg(server),
    final_url = sqlc.narg(final_url), scheme = COALESCE(sqlc.narg(scheme), scheme), ips = sqlc.narg(ips), cdn = sqlc.narg(cdn),
    asn = sqlc.narg(asn), asn_org = sqlc.narg(asn_org), country = sqlc.narg(country), cert_names = sqlc.narg(cert_names)
WHERE asset_id = $1;

-- name: MarkChanged :exec
UPDATE asset_current SET last_changed = sqlc.arg(now)::timestamptz WHERE asset_id = $1;

-- name: ListProgramAssets :many
SELECT id, kind, key, host, port, scope_status FROM asset WHERE program_id = $1 ORDER BY id;

-- name: SetAssetScope :exec
WITH a AS (UPDATE asset SET scope_status = $2 WHERE asset.id = $1 RETURNING asset.id)
UPDATE asset_current SET scope_status = $2 WHERE asset_id = $1;

-- Which of these host names a program holds.
-- name: KnownHosts :many
SELECT key FROM asset WHERE program_id = $1 AND kind = 'fqdn' AND key = ANY(sqlc.arg(names)::text[]);

-- The ports these hosts were ever found open on, but for archived services.
-- name: KnownPorts :many
SELECT DISTINCT port FROM asset_current
WHERE program_id = $1 AND kind = 'service' AND lifecycle <> 'archived' AND port IS NOT NULL
  AND host = ANY(sqlc.arg(hosts)::text[])
ORDER BY port;
