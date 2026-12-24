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
| A failed nightly backup passes for a good one ✓ | `pg_dump` fails in `loop`: the partial file is renamed `.dump`, old dumps are pruned, the day counts as done. After `BACKUP_RETENTION_DAYS` of failures, no good dump is left | `loop` in `backup.sh`: `if once` turns `set -e` off |
| A long link crashes Recon ✓ | an alerting search with a long query: past about 1,990 characters of link, the Discord message is cut at a negative index. The process dies, and again at each restart, as the message is still due | `Discord.Send` in `internal/notify/channels.go` |
| A paused program blocks verification for all | a verification waits in the queue, its program is paused or archived: the run is never claimed, and only one may be queued over all programs. The same for certificate candidates | `ClaimQueuedRun` in `runs.sql`, against `run_verification_active` and `run_candidate_active` |
| A dead service comes back to life ✓ | its host died and took it along with clean counters. One failed render, and it is `active` again, for good if the host is archived meanwhile. A candidate service on a port without HTTP does the same when its host returns | `Verdict` in `internal/lifecycle/lifecycle.go`, `followHost` in `internal/ingest/ingest.go` |
| A timeout is recorded as closed ports | a sweep where everything times out writes `port_closed`, then `port_opened` at the next one. A sweep limited by a CDN does it for every port but 80 and 443 | `recordChange` in `internal/ingest/ingest.go` |
| A host loses its CDN between two `full` | each daily `resolve` empties `cdn`, so `cdn:cloudflare` misses the host until the next port sweep | `SetDNSCurrent`, called by `host` in `internal/ingest/ingest.go` |
| `last_seen` of a host ignores verification | a host verified every day for two months matches `last_seen:>30d` | `hostAsset` in `internal/ingest/ingest.go` |

### Worth fixing

| Bug | Case | Where |
|---|---|---|
| No backoff after a failed verification or candidate run | FastRecon is down: one failed run every 5 seconds. A report that can never be ingested: the same hosts scanned back to back | `enqueueVerification`, `enqueueCandidate` in `internal/runs/scheduler.go` |
| One page can pause every render | a page that always gets a 5xx not recognized as the target's stays first in line, and pauses the dispatcher 30 seconds at each try | `render` in `internal/render/dispatcher.go` |
| An unreached host leaves the CT lane | its `full` is cut short before reaching it. With verification off, it is never port scanned | `LeaveCTLane` in `ct.sql` |
| Known names use up the CT ceiling | 40 renewals of known hosts in an hour, and a new name is held back | `admit` in `internal/ct/stream.go` |
| A name keeps a scope that just changed | a certificate or a report arrives right after an exclusion: classified with the old rules, it stays in scope until the program is refreshed | `writeName` in `internal/ct/stream.go`, `Ingest` |
| The certificate message links to an empty page | the link opens the services view, where nothing has the source `certstream` | `ctLane` in `internal/runs/scheduler.go`: needs `view=hosts` |
| An event can be lost for one channel | Discord has the message, the webhook failed. A new match joins the message waiting for its retry, and Discord never gets it | `OpenNotification` in `notify.sql` |
| Some queries answer 500 ✓ | `title:/a(?i:b)/` passes Go's check and PostgreSQL refuses it; `asn:4200000000` does not fit the column. A saved search with one never alerts | `text` and `number` in `internal/search/compile.go` |
| Editing the note of an apex rule makes a new wildcard | its recon history is lost, the certificate feed is back on, and a recon is queued under `on_new` | `patchRule` in `internal/api/programs.go` |
| A failed render reads as a change | the next success writes `render_changed`, even on a page that did not move | `Result` in `internal/render/ingest.go` |
| A dead origin takes 6 days instead of 31 hours | a failing `http` layer never brings its host's `full` forward | `Schedule` in `internal/lifecycle/schedule.go`: its `http` case is never reached |
| Stale archiving is not atomic | a crash between the move and its changes loses the changes | `archiveStale` in `internal/runs/scheduler.go` |
| A program paused during a run gets due dates back | the guard exists but every caller passes `true`. Harmless today: the due queries filter | `ProgramActive` of `inventory.Writer` |
| CSV cells can be formulas | a target's title starting with `=` runs in the spreadsheet | `searchExport` in `internal/api/search.go` |
| `BACKUP_HOUR=08` stops the backups ✓ | `08` and `09` read as bad octal numbers, and the service restarts in a loop | `hour` in `backup.sh` |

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
| "2 names from certificates" counts services: one host on 80 and 443 makes two | `Compose` in `internal/notify` |
| An alert edited during an evaluation can notify its whole result | `evaluate` in `internal/notify/evaluate.go` |
| A component removed from the configuration while failing stays a problem forever | `FailingComponents` |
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
| Ingestion | dead origins, more than 24 open ports, the CDN projection. `internal/ingest` has no test without Docker |
| Lifecycle | a render on an `inactive` service, `archiveStale`, `Retry` alone |
| Scope | a `cidr` exclusion, the sync wired to the inventory, `RefreshAll` |
| Runs | a program paused with a run queued, repeated failures, a job whose ID could not be recorded, a `500` then a retry, the `Serve` client |
| Certificates | reconnection, dropped matches, sessions. The check that an archived name is revived is vacuous: the ceiling had refused that name, so it is new when the test expects it back |
| Rendering | the limit going back up, the 30 second pause, the priority order, the cap on screenshots |
| Notifications | an alert restarted by an edit, the generic webhook, Discord's limit, giving up after 6 attempts |
| Search | facets and exports in the hosts view, paging through the feed, ignored assets left out of the unseen ones |
| API | that every private route refuses a request without a credential, the screenshot route, the switch per wildcard, paging over HTTP |
| Interface | everything: `web/` has no test. First `query.ts`, whose `quote` copies the Go one |
| Storage | a migration over existing rows, partitions across a month |
| Deployment | the backup loop and its pruning, that both Compose files agree |

## Cleanup

| What | Where |
|---|---|
| Dead code | `ingest.DefaultSignatures`, the query `CountWildcardAssets`, `JobState.Running`, the second `..` check of `parser.value`, four fields of `render.Outcome`, the raw bytes of `Client.Scan` |
| A lock with no effect: the query runs outside a transaction | `DueNotifications` |
| An index no query uses | `asset_current_suffix` |
| Near duplicates | `enqueueVerification` and `enqueueCandidate`; `config.DeadOrigin` and `ingest.Signature`; the outcome constants of `ingest` and `lifecycle` |
| Lists copied by hand from Go to the interface | see [Interface](../agents/interface.md#lists-kept-in-step-by-hand) |
| Stale text | "Alerts are sent from phase 7 on" in `settings/+page.svelte`; the header of `compose.yaml` ("FastRecon is not a service here"); `RunJobs` in `internal/api/server.go`; `lifecycle.Cadences`; "any value can be overridden" in `config.example.yml`, false for lists |
| Undocumented variables | `FASTRECON_TIMEOUT`, `RECON_VERSION`, `FINGERPRINTER_PORT`, `CERTSTREAM_PORT`, `CHROME_IMAGE`, `FINGERPRINTER_IMAGE` in `.env.example`, whose `host.docker.internal` only works in the local stack |
| Recorded but never shown | a run's job ID and runner: `runView` in `internal/api/runs.go` |
| Production has no `make` target for backup, check and restore | `Makefile` |
| `sqlc vet` runs in CI only | `make check` |
| `var/geoip` and `config.yml` enter the build context | `.dockerignore` |
