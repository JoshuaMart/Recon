---
description: The known bugs, most serious first, the decisions to take, the missing tests and the cleanup.
aside: false
---

# TODO

Known open work on what exists. New features are in the [roadmap](index.md), what is accepted as it is in
[Known limitations](limitations.md). A line leaves this page in the commit that settles it, with the pages
that describe the old behavior.

## Bugs

Found by comparing the code with its design. ✓ marks what was reproduced; the rest comes from reading the
code, so reproduce it with a test first.

### Serious

They lose data, stop a loop, or write something false in the inventory.

| Bug | Case | Where |
|---|---|---|
| A timeout is recorded as closed ports | a sweep where everything times out writes `port_closed`, then `port_opened` at the next one. A sweep limited by a CDN does it for every port but 80 and 443 | `recordChange` in `internal/ingest/ingest.go` |
| A host loses its CDN between two `full` | each daily `resolve` empties `cdn`, so `cdn:cloudflare` misses the host until the next port sweep | `SetDNSCurrent`, called by `host` in `internal/ingest/ingest.go` |
| `last_seen` of a host ignores verification | a host verified every day for two months matches `last_seen:>30d` | `hostAsset` in `internal/ingest/ingest.go` |

### Worth fixing

| Bug | Case | Where |
|---|---|---|
| One page can pause every render | a page that always gets a 5xx not recognized as the target's stays first in line, and pauses the dispatcher 30 seconds at each try | `render` in `internal/render/dispatcher.go` |
| Some queries answer 500 ✓ | `title:/a(?i:b)/` passes Go's check and PostgreSQL refuses it; `asn:4200000000` does not fit the column. A saved search with one never alerts | `text` and `number` in `internal/search/compile.go` |
| Editing the note of an apex rule makes a new wildcard | its recon history is lost, the certificate feed is back on, and a recon is queued under `on_new` | `patchRule` in `internal/api/programs.go` |
| A failed render reads as a change | the next success writes `render_changed`, even on a page that did not move | `Result` in `internal/render/ingest.go` |
| CSV cells can be formulas | a target's title starting with `=` runs in the spreadsheet | `searchExport` in `internal/api/search.go` |

### Small

| Bug | Where |
|---|---|
| The header reads "All services up" while the database is down | `summary` in `Header.svelte` |
| Candidate runs are titled "Verification", and have no filter | `runs/+page.svelte`, `runs/[id]/+page.svelte` |
| A run's page lacks its wildcard, and its sources show an index as their name | `GetRun` in `runs.sql`, `sources` in `runs/[id]/+page.svelte` |
| `current.headers` of an asset comes out in base64 | `getAsset` in `internal/api` |
| A tag with a space links to a wrong search, and terms are quoted by hand | `assets/[id]/+page.svelte`, `programs/[id]/+page.svelte`: use `quote` |
| "Did you mean" does nothing for a mistake in `has:` | `errSuggest` in `routes/+page.svelte` |
| A facet or a chip breaks a query with a top level `OR`, or a regular expression with a space | `web/src/lib/query.ts` works on text, not on the parsed query |
| A double negation prints as `--cdn:*`, which does not parse | `Not.String` in `internal/search/parse.go` |
| Two edits of a program at once, or an edit during a sync, lose one | `patchProgram` reads before its transaction |
| The untracked list fails to display if one value has two types | `programs/[id]/+page.svelte`, keyed by value |
| `last_seen` of `asset_current` moves on a scope change | `TouchAssetCurrent` |
| An unknown `view` is accepted by facets and exports | `internal/search/run.go` |

## Decisions to take

| Question | Today |
|---|---|
| Should ignored assets leave the search by default? | they only leave the unseen feed |
| Should the hosts view export hosts? | CSV and JSON list the matching services |
| Should inactive assets of a paused program be archived? | yes, after `verification.archive_after` |
| Is a name that exists without an address `active` on a recon? | yes, as for a verification |
| Should a declared URL die with its service? | it stays `active` for good: it has no HTTP result of its own |
| Is `runner.grace` worth keeping? | a run is closed at its deadline, so the longer token is refused with a `409` |
| Which settings should `.env` offer? | `runner.slots`, `fastrecon.slots`, `verification.batch`, `ct.max_per_hour`, `ct.reload` need an edit of the Compose file |
| Should an unknown setting stop the start? | it is ignored, so a typo leaves the default in place |

## Missing tests

| Area | Nothing checks |
|---|---|
| Ingestion | more than 24 open ports, the CDN projection. `internal/ingest` has no test without Docker |
| Lifecycle | `Retry` alone |
| Scope | a `cidr` exclusion, the sync wired to the inventory, `RefreshAll` |
| Runs | a job whose ID could not be recorded, a `500` then a retry, the `Serve` client |
| Certificates | reconnection, dropped matches, sessions |
| Rendering | the limit going back up, the 30 second pause, the priority order, the cap on screenshots |
| Notifications | the generic webhook, giving up after 6 attempts |
| Search | facets and exports in the hosts view, paging through the feed, ignored assets left out of the unseen ones |
| API | that every private route refuses a request without a credential, the screenshot route, the switch per wildcard, paging over HTTP |
| Interface | everything: `web/` has no test. First `query.ts`, whose `quote` copies the Go one |
| Storage | a migration over existing rows, partitions across a month |
| Deployment | the pruning of old dumps, that both Compose files agree |

## Cleanup

| What | Where |
|---|---|
| Dead code | `ingest.DefaultSignatures`, the query `CountWildcardAssets`, `JobState.Running`, the second `..` check of `parser.value`, four fields of `render.Outcome`, the raw bytes of `Client.Scan` |
| A lock with no effect: the query runs outside a transaction | `DueNotifications` |
| An index no query uses | `asset_current_suffix` |
| Near duplicates | `enqueueVerification` and `enqueueCandidate`; `config.DeadOrigin` and `ingest.Signature`; the outcome constants of `ingest` and `lifecycle` |
| Lists copied by hand from Go to the interface | see [Interface](../agents/interface.md#lists-kept-in-step-by-hand) |
| Stale text | the header of `compose.yaml` ("FastRecon is not a service here"); `RunJobs` in `internal/api/server.go`; "any value can be overridden" in `config.example.yml`, false for lists |
| Undocumented variables | `FASTRECON_TIMEOUT`, `RECON_VERSION`, `FINGERPRINTER_PORT`, `CERTSTREAM_PORT`, `CHROME_IMAGE`, `FINGERPRINTER_IMAGE` in `.env.example`, whose `host.docker.internal` only works in the local stack |
| Recorded but never shown | a run's job ID and runner: `runView` in `internal/api/runs.go` |
| Production has no `make` target for backup, check and restore | `Makefile` |
| `sqlc vet` runs in CI only | `make check` |
| `var/geoip` and `config.yml` enter the build context | `.dockerignore` |
