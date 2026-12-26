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
| Should an unknown setting stop the start? | no: the default stays in place, and Settings names it |

## Missing tests

| Area | Nothing checks |
|---|---|
| Interface | the screens, including keyboard focus in the mobile menus and the filters, returning to a Settings section after sign-in and keeping a rename across sections. Only the helpers of `src/lib` have automated tests |
| Ingestion | two reports at once on the same program |
| Lifecycle | a render and a report settling one service at once |
| Runs | a process that dies between the start of a job and its record |
| Enrichment | ASN and country lookups, unless the GeoLite2 files are on the machine |
| Storage | migrations over existing rows, but `00016`, `00018` and `00020` |
| Deployment | the pruning of old dumps, that both Compose files agree, the isolation in CI |
| Wiring | the Scaleway runner and the health checks as `serve` builds them |

## Cleanup

| What | Where |
|---|---|
| Two types for one thing | `config.DeadOrigin` and `ingest.Signature` |
| Answers of the API typed by hand, checked by nothing | `web/src/lib/types.ts` |
| Recorded but never shown | a run's job ID and runner: `runView` in `internal/api/runs.go` |
