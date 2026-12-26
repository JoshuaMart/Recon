---
description: One binary, its packages, its loops, and how they meet in the database.
---

# Architecture

How `recon serve` is put together. What it is for: [Overview](../guide/index.md).

## Packages

```mermaid
flowchart TD
  M[cmd/recon] --> A[api] & RU[runs] & RE[render] & C[ct] & N[notify]
  A --> SE[search]
  N --> SE
  RU --> IG[ingest] --> INV[inventory]
  RE --> FP[fingerprint] --> LIB([Fingerprinter library])
  RE --> INV
  C --> INV
  INV --> L[lifecycle] & SC[scope]
  SC --> CA[canon]
```

| Rule | Why |
|---|---|
| `lifecycle`, `canon`, `enrich` and `config` import nothing from the project | they are pure or leaf packages, tested without a database |
| only `cmd/recon` wires packages together | a brick is given what it needs as fields and functions (`Refresh`, `Reschedule`, `OnIngested`), so `scope` does not import `inventory` |
| only `internal/config` reads the environment | the linter (`forbidigo`) refuses `os.Getenv` elsewhere |

## The loops

`serve` in `cmd/recon/serve.go` builds them, one step of `app` per component, starts them all on one context,
and waits for them before closing the pool. A step also gives the API and the health watcher what they need of
its component, so the watcher is built after the others.

| Loop | Runs when | Reads its work from |
|---|---|---|
| `runs.Scheduler` | always. Without `fastrecon.url`, runs stay queued | queued runs, due dates |
| `runs.Scheduler.WriteReports` | always, woken by each report of a job | `run_report` |
| `render.Dispatcher` | `render.browsers` is not empty | render due dates |
| `scope.Syncer` | `scopes_extractor.url` is set | ScopesExtractor |
| `ct.Stream` | `ct.url` is set | the websocket |
| `notify.Evaluator` | always | alerting saved searches |
| `notify.Sender` | always, even with no channel | due notifications |
| `notify.Watcher` | always | one check per configured component |
| `followInventory` | always, once then every 15 minutes | the rules, then the names held by `asset_current` |
| `maintain` | always, daily | creates the monthly partitions ahead |

**The database is the only channel between loops.** A report makes a service due for a render by writing
its due date, and the dispatcher finds it on its next tick. The one shortcut is `Evaluator.Kick`, called
after a report or a render is written: it only brings the next evaluation forward, and losing it costs a
delay, never a result.

A loop therefore needs no message to resume after a crash. What was in flight is either still due, or
closed by `Scheduler.Recover` at startup ([Runs](runs.md)).

## Startup order

1. The configuration is loaded and validated.
2. Migrations run, under a lock that keeps two processes from migrating at once, then the partitions are
   created.
3. The runner is chosen. With `scaleway`, the job definition is read once, and a wrong one is logged, not
   fatal.
4. `Scheduler.Recover` settles the runs left by the previous process. It is the only step here that must
   finish before the loops start.
5. The loops start. One of them runs `inventory.RefreshAll`, which catches the inventory up with the rules, then
   `inventory.DeclareMentions`, in the background.
6. The API listens.

## Life of a host

```mermaid
sequenceDiagram
  participant W as Rule, CT or recon
  participant D as PostgreSQL
  participant S as Scheduler
  participant F as FastRecon
  participant R as Dispatcher
  participant P as Chrome
  W->>D: asset, scope status, first due date
  S->>D: takes the hosts due
  S->>F: run on this list
  F-->>S: report
  S->>D: observations, state, changes, next due dates (one transaction)
  R->>D: takes the services due for a render
  R->>P: opens the page, through the Fingerprinter
  P-->>R: page, headers, screenshot
  R->>D: fingerprint observation, technologies, changes
```

## Pitfalls

- **One process is assumed.** The queue takes its rows with `SKIP LOCKED`, but render concurrency, the CT
  cache and the politeness toward a host live in memory, and startup fails the runs another instance has in
  flight.
- **Times are truncated to the microsecond** before being written, as PostgreSQL keeps them. A Go time
  compared with one read back is otherwise never equal.
- **A signal cancels the loops at once**, gives requests in flight 15 seconds, then waits for the loops
  before the pool closes.
- **`recon version` and `recon healthcheck` run without a configuration.** The image has no shell, so the
  container probe is the binary itself.

## Tests

| Guarded | By |
|---|---|
| the commands, `version` and `healthcheck` without a configuration | `cmd/recon/main_test.go` |
| `serve` migrates, settles the runs left before, answers, and stops cleanly on its context | `TestServeStartsAndStops` |
| the sync, the renderer, the certificate feed and the channels reach the API once configured, without their secrets | `TestServeWiresWhatIsConfigured`, on local fakes |

Each brick's integration tests (`-tags integration`) start their own PostgreSQL through
`internal/store/storetest`.

Not covered: the Scaleway runner and the health checks as `serve` wires them, the daily partitions, a request in
flight when the signal comes.
