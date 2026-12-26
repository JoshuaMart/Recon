---
description: The pure state machine, the counters per layer, who may move an asset, how due dates are computed, and what breaks them.
---

# Lifecycle

How a probe result becomes a state and a next due date. What the states mean and which values are settings:
[Verification](../guide/verification.md).

```mermaid
flowchart LR
  O[outcome per layer<br/>ok, fail, error] --> A[Apply<br/>counters]
  A --> V[Verdict<br/>state]
  V --> S[Schedule<br/>due dates]
  R[host not reached] --> T[Retry<br/>due dates only]
  V & S & T --> W[(one transaction,<br/>with the observation)]
```

## Pure functions

`internal/lifecycle` has no database and no clock: time and randomness are arguments.

| Function | Contract |
|---|---|
| `Apply` | one layer's counters after one outcome. `countFailures` false (a recon) only lets an `ok` reset |
| `Verdict` | the state from **all** the stored layers, not only those of this pass |
| `Schedule` | the next dates from the state, the stage that ran and the failing layers |
| `Retry` | moves the date of a stage that measured nothing, counts nothing |

`Writer.Settle` (`internal/inventory/settle.go`) is the only caller that ties them together. It reads the
layers, applies (`applyOutcomes`), writes the state and its change, then the dates (`schedule`).

`cmd/recon/serve.go` builds the cadences from `DefaultCadences` and overrides `Resolve`, `Full` and `Dormant` only. The
curves, `Promote`, `FullFloor`, `GiveUp`, `Jitter` and the thresholds are constants.

## Counters

`asset_layer` holds two per layer, for `dns`, `tcp`, `http` and `fingerprint`.

| Outcome | Informative | Non informative |
|---|---|---|
| `ok` | 0 | 0 |
| `fail` | +1, the first one is dated | 0 |
| `error` | unchanged | +1 |

- A layer is dead at `DeadFailures` informative failures with `DeadFloor` elapsed since the first. The worst
  layer decides the state.
- Because `Verdict` reads every layer, a host whose ports are closed can be declared `inactive` by a
  `resolve` that succeeded, once the 24 hours have passed.
- `fingerprint` is skipped for death. It only counts as an observer.
- `Observers` says who must fail for `unobservable`: `dns` alone for a host, so filtered ports never do it.
  A service needs `http` and `fingerprint`, and an observer that never ran does not count as failing.
  Without a browser, no service becomes `unobservable`.

The outcomes come from `internal/ingest`: `qualify.go`, `missing` in `service.go`, and `DeadOrigin`. See
[Ingestion](ingestion.md).

## Who may move what

| Who | Moves |
|---|---|
| a verification or candidate run (`Settle` with `Verify`) | anything the verdict says |
| a recon (`Settle` without) | `candidate` or `archived` to `active`, nothing else. An `ok` still resets the counters, so a `flapping` host seen alive waits for its next probe to be `active` |
| a render (`Settle` on `fingerprint`, `Verify` true) | a declared URL to `active`, a service to or from `unobservable` |
| `followHost`, when a host is `inactive` after a verification or candidate run | its services to `inactive`, without touching their counters |
| `Schedule`, through `Plan.Archive` | `candidate` to `archived` |
| `archiveStale`, every scheduler pass, verification on or off | `inactive` and `unobservable` to `archived` |
| the CT writer | `archived` to `candidate`: see [CT](ct.md) |

A recon that lists an archived name without resolving it leaves it archived.

## Due dates

The dates on `asset_current` are the queue. No table says "to do".

| Rule | Where |
|---|---|
| only an in-scope `fqdn` gets dates. `Settle` clears them otherwise, and `Ingest` reads the program's state when the report arrives | `Settle`, `SyncSchedule` |
| **the stage that ran always moves its own date past now**, or the host is due again on the next tick, forever | `Schedule`, `Retry` |
| a `full` contains a `resolve`: a host due for both is only taken by the `full` | `DueResolve` |
| a failing host's `full` never comes back sooner than `FullFloor`: with the oldest date, it would starve the rest | `Schedule`, `Retry` |
| the tier returns to 0 on any state change, and grows on every flapping pass, whichever stage ran | `Settle` |
| a service failing on `http` brings its host's `full` forward along the flapping curve, and never pushes it back: it has no date of its own | `Recheck`, called by `recheck` in `internal/ingest` |
| a candidate promoted by a `resolve` gets its `full` at a random point of `Promote`. One promoted by a `full` does not need another | `Schedule` |
| a recon writes dates only on a host it created or moved | `Settle` |
| a rule or program change clears and fills dates in its own transaction | `SyncSchedule` |

A target missing from the report is settled with no outcome, like one listed but not reached. A run that
fails or times out moves nothing: its hosts stay due, and the program waits before its next run
([Runs](runs.md#the-queue)).

Selection is `enqueueDue` in `internal/runs/queue.go`. A partial unique index allows one queued
or running verification, so the insert is attempted on every pass and usually does nothing. Hosts in the CT
lane are excluded from it, and have their own queries.

`ProbeHostNow` and `ScheduleFullNow` (manual entry) write the epoch, so the host is ahead of any backlog: with the
current time, it would wait behind it. `ScheduleFullNow` does not check for `archived`: declaring an archived host again probes it once, and it revives if it answers.

## Pitfalls

- **`Verdict` asks for an `ok` to leave `candidate`, `inactive` or `archived`.** From any other state, no
  failing layer means `active`. `inactive` is in the list because `followHost` leaves clean counters: a single
  `error`, from a failed render for instance, would read as healthy.
- **An open port without HTTP is an `error`, so it never revives its service.** Ingestion moves an `inactive` or
  `archived` one back to `candidate` itself, or an open database would stay hidden behind a dead state.
- **`flapping` has no exit without an `ok` or a death.** An `error` does not clear an informative failure,
  so a host that refused once and is filtered since keeps its daily `full`, and never turns `unobservable`.
- **Declared URLs have no `http` layer**, although `Observers` lists it. They never leave `active`, even
  when their service is archived. IP assets have no layer at all, and keep their first state.
- **`GiveUp` counts from `first_seen`** and is read at the end of the curve only, so a new candidate leaves
  around day 16. An old name revived by a certificate is archived again at the end
  of its curve, about 4 days, not 14.
- **`Settle` takes no row lock.** A render and a report can settle the same service at once, each on the
  other's old counters. The next pass corrects it.
- **On a host open everywhere, an open port without HTTP revives nothing**: its dead service stays dead
  ([Ingestion](ingestion.md#qualification)).

## Tests

| Guarded | By |
|---|---|
| transitions, three failures and a day, observers, a recon that only resets | `lifecycle_test.go` |
| curves, promotion, dormant states, `Retry`, jitter, no date left in the past | `schedule_test.go` |
| what a recon may move, the end of a candidate's curve, a tier that starts over, who gets dates, `Recheck` | `internal/inventory/settle_integration_test.go` |
| death by ports and by `nxdomain`, services following and coming back, filtered hosts, wildcard answers, a dead origin, archiving with its change | `internal/runs/verification_lifecycle_integration_test.go` |
| unreached hosts, what goes first, a backlog that drains, a paused program, failed runs that back off, a report after a pause | `internal/runs/verification_schedule_integration_test.go` |

Not tested: a render and a report settling one service at once.
