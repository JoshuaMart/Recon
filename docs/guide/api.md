---
description: The reference of the HTTP API, for scripts. Authentication, routes, parameters, answers, pagination.
---

# HTTP API

Everything the interface does goes through this API, so a script can do it too. Answers are JSON, times are
UTC in RFC 3339, identifiers are UUIDs.

```sh
export RECON=http://localhost:8080 KEY=your-api-key
curl -s -G "$RECON/api/search" -H "Authorization: Bearer $KEY" \
  --data-urlencode 'q=tech:nginx@<1.25 status:2xx' | jq -r '.rows[].key'
```

## Authentication

| Caller | Sends |
|---|---|
| a script | `Authorization: Bearer <api key>` on every request |
| the browser | a session cookie, given for the API key by `POST /api/session`, valid 30 days |

Everything under `/api` needs one of the two, but `GET /api/health` and signing in or out. A write with the
cookie must also come from the public URL's origin. A bearer key has no such rule: use it in scripts.

A remote scan job calls two routes of its own, `GET /runs/{id}/targets` and `POST /runs/{id}/report`, with a
token made for its run. It never holds the API key, and the key does not open them. See
[Runs and runners](runs.md).

## Conventions

| Topic | Rule |
|---|---|
| Body | JSON, 1 MiB at most. An unknown field is refused, so a typo is never ignored |
| Pages | `GET /api/search` and `GET /api/changes` answer a `next` cursor while there is more: send it back as `cursor`, with the same query and view |
| Other lists | complete, but runs (the last 100) and notifications (the last 30) |
| Asked, not promised | a recon, a render or a probe answers `200` with `queued: false` and a `reason` when nothing will happen |

Read every page:

```sh
next=
while :; do
  page=$(curl -s -G "$RECON/api/search" -H "Authorization: Bearer $KEY" \
    --data-urlencode 'q=port:8443' -d limit=500 -d "cursor=$next")
  jq -r '.rows[].key' <<<"$page"
  next=$(jq -r '.next // empty' <<<"$page")
  [ -n "$next" ] || break
done
```

## Search

`q` is a query in the [search language](search.md). Empty, it matches everything.

| Route | Parameters | Answers |
|---|---|---|
| `GET /api/search` | `q`, `view`, `limit` (50, at most 500), `cursor` | `query` as understood, `view`, `rows`, `limit`, `next` |
| `GET /api/search/facets` | `q`, `view` | `facets`: for each, its 20 most frequent values, with `count` and the `term` to add to the query |
| `GET /api/search/fields` | | `fields` (name, kind, values, doc, example) and what `has` accepts |
| `GET /api/search/export` | `q`, `view`, `format`, `omit` | a stream, at most 100,000 rows |
| `GET /api/search/export/count` | `q`, `view`, `omit` | `urls`, the lines of that export of URLs, and `all`, without `omit` |

| `view` | Rows |
|---|---|
| `services`, the default | services and declared URLs |
| `hosts` | names and addresses with a match, each with its matching `services` |
| `assets` | every kind of asset |

| `format` | Gives |
|---|---|
| `json`, the default | one JSON row per line |
| `csv` | a header, then one row per asset |
| `urls` | one URL per line, without duplicates |
| `hosts` | one name or address per line, without duplicates |

`csv` and `json` list the matching assets themselves, also with `view=hosts`.

`omit=twins` leaves out, in any format, the HTTP addresses that HTTPS replaces
([which ones](search.md#without-the-http-duplicates)). Nothing is left out by default.

## Assets

| Route | Body | Answers |
|---|---|---|
| `GET /api/assets/{id}` | | `asset`, `current` state, `technologies`, failures per layer in `layers`, `pivots`, `children`, `triage` |
| `GET /api/assets/{id}/changes` | | `changes`, newest first |
| `GET /api/assets/{id}/screenshots` | | `screenshots`, newest first, with `url` and `thumbnail_url` |
| `GET /api/screenshots/{key}` | | the JPEG |
| `PATCH /api/assets/{id}/triage` | `state`, `tags`, `note`, `seen` | the triage. `tags` replaces the list, `seen: true` does what opening the asset does |
| `POST /api/assets/{id}/render` | | `queued`, `reason` |
| `POST /api/assets/{id}/probe` | | `queued`, `reason`, `host` |

`state` is `new`, `seen`, `interesting` or `ignored`.

## Changes

| Route | Parameters or body | Answers |
|---|---|---|
| `GET /api/changes` | `q` (the language, plus `change:`), `view` (`unseen` by default, or `all`), `run`, `cursor` | `changes`, 100 a page, newest first |
| `GET /api/changes/unseen` | | `unseen`, and `capped` when it stopped counting at 1000 |
| `POST /api/changes/seen` | `q`, `run` | `assets`: how many were marked, over everything the filter matches |

## Programs and scope

| Route | Body | Answers |
|---|---|---|
| `GET /api/programs` | | `programs`, with their open rules and wildcards counted |
| `POST /api/programs` | `name`, `platform`, `auto_scan` | `201`, a manual program |
| `GET /api/programs/{id}` | | the program, its `rules` open and closed, `wildcards`, `untracked` scopes |
| `PATCH /api/programs/{id}` | `name`, `state`, `auto_scan` | the program |
| `POST /api/programs/{id}/rules` | `kind`, `matcher`, `pattern`, `note` | `201`, the rule, and in `inventory` what it moved |
| `PATCH /api/programs/{id}/rules/{rule}` | `close: true`, or the fields to change | the rule. An edit closes it and opens another, with a new `id`, unless only its `note` changes |
| `POST /api/programs/{id}/assets` | `entries`: 1 to 1000 hosts or URLs | `entries`, each with its scope, whether it is new, or its `error` |
| `POST /api/sync` | | what the pass created, archived, opened and closed |

| Field | Values |
|---|---|
| `state` | `active`, `paused`, `archived` |
| `auto_scan` | `off`, `on_new`, or `null` for the global default |
| `kind` | `include`, `exclude` |
| `matcher` | `apex`, `fqdn`, `url_prefix`, `cidr` |

A synced program keeps its name, and a synced rule cannot be changed: both answer `409`.

## Wildcards and runs

| Route | Parameters or body | Answers |
|---|---|---|
| `GET /api/wildcards` | `program`, `inactive=true` to include the inactive ones | `wildcards`, never scanned first, then the oldest recon |
| `PATCH /api/wildcards/{id}` | `ct_watch` | turns the certificate feed on or off for it |
| `POST /api/wildcards/{id}/recon` | | `queued`, `reason`, `run_id` |
| `POST /api/wildcards/recon` | `oldest` (1 to 500), `program_id` | the same, for each of the N oldest |
| `GET /api/runs` | `program` | the last 100 `runs`, with their ingestion counters |
| `GET /api/runs/{id}` | | one run, with the metadata of its report |

A recon sends traffic to real targets as soon as a slot is free.

## Saved searches

| Route | Body | Answers |
|---|---|---|
| `GET /api/saved-searches` | | `saved_searches` |
| `POST /api/saved-searches` | `name`, `query`, `view` (`services` or `hosts`), `alert` | `201` |
| `PATCH /api/saved-searches/{id}` | any of the same | the saved search |
| `DELETE /api/saved-searches/{id}` | | `204` |

## The instance

| Route | Answers |
|---|---|
| `GET /api/health` | public. The state of the database, sync, browsers and certificate feed, never why. `503` only when the database does not answer |
| `GET /api/activity` | the runs, renders, feed and sync now, and in `problems` what fails, since when and why |
| `GET /api/notifications` | the last `notifications`, sent or not, and the `channels` set |
| `GET /api/settings` | the configuration in effect in `config` and the `defaults`, without the secrets. In `sources`, `file` or `environment` for each key given a value. In `ignored`, the names that are no setting. In `screenshots`, the space they take |
| `POST /api/session` | takes `key`, answers `204` and the cookie |
| `DELETE /api/session` | `204`, the cookie is cleared |

## Errors

```json
{"error": "unknown_field", "detail": "unknown field \"techs\"", "field": "techs", "suggest": "tech"}
```

| Status | `error` |
|---|---|
| `400` | `syntax_error` (with `position`), `unknown_field`, `bad_value`, `bad_cursor`, `bad_field`, `bad_body`, `bad_rule`, `no_change` |
| `401` | `unauthenticated` |
| `403` | `bad_origin`: a write with the cookie from another origin |
| `404` | `not_found`: an unknown or malformed id, an unknown route, or a method the route does not have |
| `409` | `owned_by_sync`, `rule_already_open`, `rule_closed`, `exists`, `sync_running`, `sync_refused` |
| `500` | `internal`: the reason is in the server log |
| `502`, `503` | `sync_failed`; `sync_disabled` |

There is no route to delete a program, a rule or an asset
([P2](principles.md#p2-nothing-is-deleted)).

Under the hood: [HTTP API](../agents/api.md).
