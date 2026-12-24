-- The hosts a certificate or a page names, under a wildcard of an active
-- program that does not know them. The program is the wildcard's: a page of one
-- program can name a host of another. One row per host and program, with one
-- place that names it.
-- name: MentionedHosts :many
WITH mention AS (
  SELECT DISTINCT ON (host) lower(rtrim(n, '.'))::text AS host, m.place, m.key AS seen_on
  FROM (
    SELECT 'certificate'::text AS place, key, unnest(cert_names[1:sqlc.arg(per_asset)::int]) AS n FROM asset_current WHERE lifecycle <> 'archived'
    UNION ALL
    SELECT 'page', key, unnest(external_hosts[1:sqlc.arg(per_asset)::int]) FROM asset_current WHERE lifecycle <> 'archived'
    UNION ALL
    SELECT 'redirect', key, unnest(redirect_hosts[1:sqlc.arg(per_asset)::int]) FROM asset_current WHERE lifecycle <> 'archived'
  ) m
  WHERE left(n, 2) <> '*.'
  ORDER BY host, m.place, m.key
)
SELECT DISTINCT w.program_id, mention.host, mention.place, mention.seen_on
FROM mention
JOIN wildcard w ON mention.host = w.apex OR right(mention.host, length(w.apex) + 1) = '.' || w.apex
JOIN scope_rule r ON r.id = w.rule_id AND r.valid_to IS NULL
JOIN program p ON p.id = w.program_id AND p.state = 'active'
WHERE NOT EXISTS (SELECT 1 FROM asset a WHERE a.program_id = w.program_id AND a.kind = 'fqdn' AND a.key = mention.host)
ORDER BY w.program_id, mention.host;
