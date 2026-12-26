---
description: The four layers of data, keys, partitions, who writes the denormalized columns, and how to change the schema.
---

# Data model

What the tables guarantee and who writes them. The columns are in `db/migrations`, the vocabulary in the
[Glossary](../guide/glossary.md).

## Four layers of data

```mermaid
flowchart LR
  A[asset<br/>identity] --> O[observation<br/>what a scanner saw]
  O --> C[asset_current<br/>flattened for search]
  O --> H[change<br/>what moved]
  A --> H
```

| Layer | Mutability |
|---|---|
| `asset` | never deleted. Only `scope_status` and `last_seen` move |
| `observation` | append only, except the confirmation of the last row |
| `asset_current`, `asset_layer`, `asset_tech` | rewritten |
| `change` | append only |

An `observation` row means "this state held from `observed_at` to `last_confirmed_at`". It is not one row per
probe.

## Tables

```mermaid
erDiagram
  program ||--o{ scope_rule : has
  scope_rule ||--o| wildcard : "include apex"
  program ||--o{ asset : owns
  asset ||--o{ asset : "parent of"
  asset ||--|| asset_current : "projected to"
  asset ||--o{ asset_layer : "counters per layer"
  asset ||--o{ observation : "observed by"
  asset ||--o{ change : "changed by"
  asset ||--o{ asset_tech : runs
  asset ||--o{ screenshot : "rendered as"
  asset ||--o| triage : "your state"
  wildcard ||--o{ run : "recon of"
  run ||--o{ observation : produced
  run ||--o{ change : caused
```

`run_report` holds the report of a job between its arrival and its writing, compressed. Its row goes with the end of the
run ([Runs](runs.md#taking-a-report)).

Outside the inventory: `untracked_scope` and `scope_sync` ([Scope](scope.md)), `ct_session` and `ct_apex`
([Certificate Transparency](ct.md)), `saved_search`, `notification` and `health_state`
([Notifications](notifications.md)), `render_state` ([Rendering](rendering.md)).

## Keys

An asset is unique on `(program_id, kind, key)`. The same name in two programs is two assets, each judged by
its own rules.

| Kind | Key | Parent | Observed layers | Due dates |
|---|---|---|---|---|
| `fqdn` | canonical name | none | `dns`, `tcp` | resolve, full |
| `ip` | canonical address | none | none | none |
| `service` | `host:port/tcp`, IPv6 in brackets | its host | `http`, `fingerprint` | render |
| `url` | canonical URL | its service | `fingerprint` | render |

- Build a service key with `inventory.ServiceKey`, a host's kind and key with `inventory.HostAsset`.
- No scan creates a `url`. A path is where a redirect landed that day, so it stays in the observation.
- `host`, `port` and `parent_asset_id` are set at creation and never corrected later.
- `discovery_path` holds the one step that created **this** asset. "Why is this here" is answered by walking
  the parents.
- Ids are `uuidv7()`, native to PostgreSQL 18: an older server cannot run the migrations.

## Who writes `asset_current`

One row per asset, created with it by `Writer.Upsert`. Search, the schedulers and the render queue read only
this table for their filters.

| Columns | Written by |
|---|---|
| identity, `first_seen` | `Writer.Upsert`, once |
| `scope_status` | `Writer.Upsert` and `Refresh`, always together with `asset` |
| `lifecycle`, `lifecycle_since` | `Writer.SetLifecycle`, and `ArchiveStale` in bulk |
| resolve and full dates, `backoff_tier` | `Writer.Settle`, `SyncSchedule`, manual entry, probe now, the CT feed |
| DNS, TCP, HTTP (`scheme` included), network | ingestion only |
| render columns, `browser_status`, `browser_title`, `render_failures` | `internal/render` only |
| `page_status`, `page_title` | PostgreSQL: generated from the probe's and the browser's |
| `next_render_at`, `render_priority` | `internal/render`, the triggers of ingestion and the API, `SyncSchedule` |
| `cert_names` | ingestion only, with the HTTP columns: the names of the last certificate, for `DeclareMentions` |
| `ct_lane` | set by the CT feed, cleared when a candidate run ends |

- A lifecycle move must write its `change`: use `SetLifecycle` of the writer, not the query of the same name.
- Triage is not copied here. Search joins `triage`, and a missing row reads as `new`.
- `last_seen` moves when a scanner got an answer, from any run, and never on a scope move. A URL's does not move
  after its creation.
- The asset endpoint returns the row as is: a new column appears in the API.
- **Read `page_*` to show an answer**, `status_code` and `title` to reason on the probe (`withoutTwins`). A title goes with
  its status: when the two disagree, the probe's title belongs to a page the browser did not get.

`asset_tech` is a table rather than an array, because a version filter must bind to **its** technology.
`version` is an `int[]`, compared element by element, `NULL` when it does not parse.

## Partitions

`observation` and `change` are partitioned by month on `observed_at` and `at`. The date is part of the primary
key, so pass it with the id.

- There is **no default partition**: a write in a month without one fails. `EnsurePartitions` creates the
  current month and the next two, at startup and daily. The month is the UTC one, whatever the time it is given.
- The bounds are dates read in the session's time zone. The database stays in UTC.
- A test with a fixed clock must call `EnsurePartitions` for its own month.
- Nothing is purged. The partitions exist so that a purge could be a `DROP TABLE`.

## Changing the schema

1. Add `db/migrations/000NN_name.sql`, with `-- +goose Up` and `-- +goose Down`. Never edit one that was
   released. A function body needs `StatementBegin` and `StatementEnd`.
2. Add or change the queries in `db/queries`.
3. Run `make sqlc`, with the sqlc version CI pins: the generated files carry it, and `sqlc diff` compares them
   whole.
4. Run `make check`, then `make test-integration`.

`serve` applies the migrations at startup, before anything else runs, under a session lock. sqlc reads
the schema from the same files, so a column exists in Go only once it is in a migration.

- **Closed lists are `CHECK` constraints**: kinds, sources, triggers, runners, notification kinds. A new value
  needs a migration before the code that writes it. `change.kind` has none: its list is in
  `internal/search/feed.go`, and a kind missing there cannot be filtered on.
- **Some partial unique indexes are locks**: one open rule per meaning, one active recon per wildcard, one
  verification and one candidate run at a time. Their `ON CONFLICT ... WHERE` must repeat the index predicate.
- A new column on `asset_current` that search filters on also needs its field in `internal/search/fields.go`.
- Queries live in `db/queries`, except those the search compiler builds.

## Tests

| Guarded by | Invariant |
|---|---|
| `internal/store/store_integration_test.go` | the migrations down to nothing and up again, 00016, 00018 and 00020 over existing rows |
| `internal/store/partitions_integration_test.go` | the UTC month and the two after it, from any day |
| `internal/store/backup_integration_test.go` | the backup script: a dump restores, a truncated or failed one costs nothing |
| `internal/inventory/inventory_integration_test.go` | `asset` and `asset_current` agree |

`storetest.New` gives a test its own migrated PostgreSQL 18, copied from one container per package. To test a
migration over rows, take one and go down to the version before it. `sqlc diff` in CI refuses stale generated code.

Not tested: the other migrations that rewrite rows (00004, 00005, 00012).
