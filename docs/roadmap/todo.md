---
description: The known bugs, most serious first, the decisions to take, the missing tests and the cleanup.
aside: false
---

# TODO

Known open work on what exists. New features are in the [roadmap](index.md), what is accepted as it is in
[Known limitations](limitations.md). A line leaves this page in the commit that settles it, with the pages
that describe the old behavior.

## Bugs

None known. One that is found and not fixed at once goes here, most serious first, with a concrete case and the
file it is in.

## Decisions to take

| Question | Today |
|---|---|
| Should ignored assets leave the search by default? | they only leave the unseen feed |
| Should the hosts view export hosts? | CSV and JSON list the matching services |
| Should inactive assets of a paused program be archived? | yes, after `verification.archive_after` |
| Is a name that exists without an address `active` on a recon? | yes, as for a verification |
| Is a sweep where everything timed out an `http_changed`? | yes: once when the service stops answering, and once more with a render when it is back. Ports are not reported closed in that case |
| Should a declared URL die with its service? | it stays `active` for good: it has no HTTP result of its own |
| Is `runner.grace` worth keeping? | a run is closed at its deadline, so the longer token is refused with a `409` |
| Which settings should `.env` offer? | `runner.slots`, `fastrecon.slots`, `verification.batch`, `ct.max_per_hour`, `ct.reload` need an edit of the Compose file |
| Should an unknown setting stop the start? | it is ignored, so a typo leaves the default in place |

## Missing tests

| Area | Nothing checks |
|---|---|
| Ingestion | more than 24 open ports. `internal/ingest` has no test without Docker |
| Lifecycle | `Retry` alone |
| Scope | a `cidr` exclusion, the sync wired to the inventory, `RefreshAll` |
| Runs | a job whose ID could not be recorded, a `500` then a retry, the `Serve` client |
| Certificates | reconnection, dropped matches, sessions |
| Rendering | the limit going back up, the priority order, the cap on screenshots |
| Notifications | the generic webhook, giving up after 6 attempts |
| Search | facets and exports in the hosts view, paging through the feed, ignored assets left out of the unseen ones |
| API | that every private route refuses a request without a credential, the screenshot route, the switch per wildcard, paging over HTTP |
| Interface | the screens: only `query.ts` has tests |
| Storage | a migration over existing rows, partitions across a month |
| Deployment | the pruning of old dumps, that both Compose files agree |

## Cleanup

| What | Where |
|---|---|
| Two types for one thing | `config.DeadOrigin` and `ingest.Signature` |
| Lists copied by hand from Go to the interface | see [Interface](../agents/interface.md#lists-kept-in-step-by-hand) |
| Recorded but never shown | a run's job ID and runner: `runView` in `internal/api/runs.go` |
