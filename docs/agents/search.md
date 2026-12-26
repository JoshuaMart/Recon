---
description: The query compiler, what NULL and negation do, cursors, facets and the feed, and how to add a field.
---

# Search

How `internal/search` turns text into SQL, and what its callers rely on. The language itself:
[Search language](../guide/search.md).

```mermaid
flowchart LR
  T[text] -->|Parse| A[AST]
  A -->|String| T
  A -->|Compile| W[WHERE + args]
  W --> S[Search] & F[Facets] & X[Export] & M[Matches]
  A -->|compile, feed = true| FW[WHERE + args] --> FE[Feed, MarkSeen]
```

## Contracts

| Contract | Where |
|---|---|
| `Parse` knows no field: it checks the shape. `Compile` refuses unknown fields and bad values | `parse.go`, `compile.go` |
| A query from a user fails as `*SyntaxError`, `*QueryError` or `ErrBadCursor`, which the API answers as `400`. Any other error is a `500` | `searchError` in `internal/api/search.go` |
| Every value is a bind parameter. Only column expressions from the registry reach the SQL text | `compiler.arg` |
| A compiled condition is written over the aliases of `From`: `ac`, `p`, `a`, `tr` | `compile.go` |
| Arguments are numbered from `$1`. Callers add theirs with `Args.Bind`, in a statement before the one that passes both the text and the arguments | `compile.go` |
| `String()` prints what `Parse` reads back with the same meaning | `Quote` in `ast.go` |

`run.go` holds what every read shares (`prepare`, `checked`) and `Search`. Each other read has its file:
`facets.go`, `export.go` with `twins.go`, `matches.go`, `feed.go`. Conditions on values are in `values.go`, versions in `tech.go`.

Use `Quote`, or build a `Term` and print it, to write a query from Go: facets, pivots and the certificate
notification do. `quote` in `web/src/lib/query.ts` is a copy of the same rule: change both.

**The interface does not use the AST.** Its filters and terms split and join the text in
`web/src/lib/query.ts`, which knows quotes, parentheses, expressions and `NOT`. A query with a top level `OR` is
one term there, and takes parentheses when a term is added. It ignores the `Term` of a facet and writes its own, to
hold several values in one term.

## NULL and negation

Each term, `has:` included, compiles to `COALESCE((condition), false)`. Without it, a comparison with an
empty column is NULL, `NOT NULL` is NULL, and `-cdn:cloudflare` would silently drop every asset with no
CDN. A new kind of condition goes through `compiler.node`, never around it.

A missing `triage` row means `new`: compare `COALESCE(tr.state, 'new')`, never `tr.state`.

## Versions

`asset_tech.version` is an `int[]`, which PostgreSQL compares element by element, a prefix being smaller
than what extends it. `bounds` turns a partial version into a half-open interval: `1.24` is
`[{1,24}, {1,25})`, and each operator uses one end of it. Do not pad with zeros: `1.24.0` would then equal
`1.24`.

Both sides go through `fingerprint.ParseVersion`. The name and the version are tested in one `EXISTS`, on
one row, which is what binds a version to its technology.

## Views and kinds

- `prepare` narrows the services view to `service` and `url`, unless `MentionsKind` finds a `kind:` that is
  asked for. A negated one does not count: `-kind:url` still means services.
- The hosts view matches assets first, then folds them by program and host. A host is returned when any
  asset on it matches, the host itself included.
- `Facets` and `Export` do not fold: in the hosts view they count and list the matching assets.
- `prepare` fills in the default view and refuses an unknown one, for every read.
- Saved searches accept `services` and `hosts` only, by a check in the API and one in the table.

## Cursors

A search cursor is the view, `first_seen` and the asset id. A feed cursor is `feed`, the change's time and
its id. One from another view is refused rather than restarting or skipping. The query is not part of it, so
a client that changes the query must drop its cursor. Ages are computed again on each page, from
`Request.Now`.

The order has to stay the one of the index it walks: `asset_current_first_seen` for results, `change_feed`
for the feed.

## The feed

`Feed` is the same compiler over the same `From`, joined to `change`. `change:` is not in the registry: it
only compiles with `feed` set, so a search refuses it instead of ignoring it, and `/api/search/fields` does
not list it. A new kind of change is added to `ChangeKinds`, and to `changeKinds` in
`web/src/lib/change.ts`.

The other terms filter on the **asset as it is now**, not as it was at the time of the change.

Unseen is `change.at` after the asset's `seen_at`, ignored assets left out. `MarkSeen` works on assets: it
hides all their changes, not only those the query selects. A change's time is taken at the start of the
transaction that wrote it, so a report being ingested while its asset is marked as seen commits changes that
are already seen.

## Matches

`Matches` is what the [alerts](notifications.md) read. It takes a `Querier`, so it runs in the evaluator's
transaction. Past `MaxMatches` it returns `ErrTooManyMatches` and no list: a truncated one would differ from
pass to pass, and read as assets entering.

## HTTP duplicates in an export

`withoutTwins` narrows the compiled condition, so `MaxExport` counts the rows kept.

- **A twin is looked for among the rows that match**, never in the whole inventory: a search on port 80 would lose
  addresses that nothing in the file replaces. For the same reason an `inactive` or `archived` HTTPS replaces nothing.
- **It is found by its key in `asset`**, which has the unique index. By host and port, the join reads the whole table.
- `searchExportCount` reads the export twice through the same writer, so its number is the one of the file.

## Adding a field

1. A column in a migration, its producer's query, then `make sqlc`.
2. A line in `fields.go`, with a `Doc` and an `Example`. The API and the interface's panel follow.
3. `hasFields`, if `has:` should accept it: it is a separate map.
4. For a new `Kind`, a branch in `compiler.value`. Without one the field fails at run time, not at build time.
5. The table of `docs/guide/search.md`, with an example that runs.
6. Its value on the asset of `TestEveryFieldReadsItsColumn`, which runs the `Example` against it.

## Pitfalls

- **A regular expression is checked by Go, then by PostgreSQL** (`checkRegexes`), which runs it: `(?i:x)` passes
  the first and not the second. The dialects still differ on what both accept: `\b` is a word boundary in Go and
  a backspace in PostgreSQL. A new read of the language must call it, or a bad expression is a `500`.
- **A query is read by character, not by byte**: `à` holds a byte that is a space in Latin-1. A query that is
  not UTF-8, or holds a NUL, is refused by `Parse`, since PostgreSQL would.
- **A facet must give a term the language takes**: a target can answer `999`, so a status class is any digit.
- **A number is bounded by its column** (`integer`): past it, PostgreSQL refuses the parameter. `asn` is a
  `bigint`, since AS numbers go up to 4294967295.
- **Most fields have no index.** Globs, `lower(column)` and `unnest` read the table. The GIN indexes on
  scripts and cookies serve the pivot counts (`@>`), not `script:` or `cookie:`.
- **Quoting does not make `*` literal.** No syntax does.
- **`last_changed` is NULL until a change**, so `last_changed:>30d` misses the assets that never moved, and
  `-last_changed:<30d` does not.
- **An export error comes after the headers.** `Validate` runs first so that a bad query is a `400`. What
  fails later truncates the body, and only the log says so.

## Tests

| Guarded | By |
|---|---|
| printing back to the same tree, precedence, quoting, spaces and accents, where an error points | `parse_test.go` |
| ages past what a duration holds | `compile_test.go` |
| every field and `has:` on its own column, their negations, dates, networks, LIKE's wildcards | `fields_integration_test.go` |
| the version table row by row, examples against a known inventory, refusals | `language_integration_test.go` |
| paging, cursors, negated kinds, folding, facets against what their terms select, exports, matches | `views_integration_test.go` |
| which HTTP address HTTPS replaces, in an export | `twins_integration_test.go` |
| the feed's paging, run and `change:`, unseen, marking as seen | `feed_integration_test.go` |
| the routes, export formats, `change:` refused outside the feed | `internal/api` |

- **`TestEveryFieldReadsItsColumn` runs the `Example` of every field** on one asset that has everything and
  two that have nothing, empty or never measured: a new field needs its value there.
- **`TestEveryQueryOnThePageRuns` runs the guide page**: every inline code span holding a field and a value,
  and the lines of the first code block. That block must stay the first one, and without a language. An
  example that must fail goes in a labelled block, and a colon in the prose between two code spans of one line
  is read as a query.
- No test: the cap on exports.
