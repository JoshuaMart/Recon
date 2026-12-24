---
description: Scope rules, how they match, how the ScopesExtractor sync writes them, and how the inventory follows.
---

# Scope

`internal/scope`, and `Refresh` in `internal/inventory/refresh.go`. What it is for:
[Programs and scope](../guide/programs.md).

## Rules

A `scope.Rule` is `(kind, matcher, pattern)`, with the pattern already canonical. Two constructors build one,
and nothing else should:

| Constructor | Input | Refuses by |
|---|---|---|
| `ParseRule` | a rule typed by hand, matcher given | an error, answered as `400 bad_rule` |
| `FromScopeValue` | a ScopesExtractor value and its type, matcher deduced | a reason, stored in `untracked_scope` |

- `FromScopeValue` looks at the **type** first, against an allow list (`trackedTypes`). A type it does not
  know is untracked, even if the value is a valid host. So is a range of addresses (`10.0.0.1-10.0.0.9`): it is
  neither a name nor a network.
- A URL with neither path nor port becomes an `fqdn` rule, or a `cidr` one for an address. A path or a port
  without a scheme is read as `https://`.
- What a rule means is never updated: an edit closes the row and opens another in the same transaction. Its note
  is not part of it, and is changed in place.
- The unique index on open rules includes `origin`: the same rule may be open twice, once from the sync and
  once local. An apex open under both origins has **two wildcards**.

## Matching

`Classifier.Classify` checks every exclude, then every include. The first match wins, so an exclude always
beats an include, however specific.

| Matcher | Include reaches | Exclude reaches |
|---|---|---|
| `apex` | the name and everything under it, on label boundaries | the same, the apex itself included |
| `fqdn` | the host, its services, its URLs | the same |
| `cidr` | assets whose **host is an address** | the same |
| `url_prefix` | URLs under it, the service on its port, the host | URLs under it only |

- `url_prefix` compares canonical URLs on a path segment boundary, scheme and port included: `/app` covers
  `/app/x`, not `/application`.
- A `cidr` rule never looks at what a name resolves to. A host in an excluded network stays in scope.
- `exclusions` in `internal/runs/request.go` hands FastRecon the `fqdn` and `apex` exclusions of the moment.
  Hosts they cover never appear in a report.

## The sync

`Syncer.Run` in `sync.go`. The fetch happens before the transaction, everything else inside one.

```mermaid
sequenceDiagram
  participant S as Syncer
  participant X as ScopesExtractor
  participant D as PostgreSQL
  S->>X: GET / with X-API-KEY
  X-->>S: scopes and count
  S->>D: begin, try the advisory lock
  S->>D: lock the synced programs (FOR UPDATE)
  Note over S: refuse if too many active programs are gone
  loop each program of the answer
    S->>D: upsert, close and open rules, untracked
    S->>D: Refresh, if a rule moved
  end
  S->>D: archive what is gone, clear its due dates
  S->>D: record the summary, commit
```

- `count` must equal the number of scopes, or the answer is taken as truncated and refused.
- The lock is `pg_try_advisory_xact_lock`: a second pass gets `ErrRunning` at once and records no failure.
- `scope_sync` is written outside the transaction for the start and the failure, so a refused pass leaves a
  trace. The health check compares the last error with the last success.
- The guard counts **active programs**, not rules: an answer that keeps every program and drops most of their
  scopes is applied.
- Rules are reconciled for every program in the answer, whatever its state. An archived program's rules stay
  open, which is why its return needs no rule write.
- Only `archived_by = 'sync'` is reactivated. Setting `archived` without `archived_by` breaks a `CHECK`.
- `FOR UPDATE` on a program blocks inserts that reference it (rules, assets, changes) until the pass commits,
  through their foreign keys. Keep the pass short: no network call inside.

`scope` cannot import `inventory`, which depends on it: `Refresh` and `Reschedule` are injected by
`cmd/recon/serve.go`.

## Refresh

**Every rule write must call `inventory.Refresh` in the same transaction**, or assets keep the status the old
rules gave them. The callers are the sync, `openRule` and `patchRule` in `internal/api/rules.go`, and
`RefreshAll` at startup, one transaction per program. It does, in order:

1. declare what each include `fqdn` and `url_prefix` names, as candidates;
2. classify every asset of the program, and write `scope_changed` for those that move;
3. `SyncSchedule`: clear the due dates of what may not be probed or rendered, give one to what may and has
   none;
4. queue a recon for each wildcard created **by this call**, if auto-scan is on and the program is active.

`NewWildcards` recognizes them by `created_at` equal to `now`: pass the same microsecond-truncated `now` to
`OpenRule` and `Refresh`, or auto-scan silently does nothing. A state change needs `SyncSchedule` alone.

## Wildcards

`scope.OpenRule` creates the `wildcard` row, one per include apex **rule**, not per apex. Do not call the
generated `OpenRule` directly.

- A reopened rule, or an edited one, is a new row: no recon history,
  `ct_watch` back on, and a recon queued under `on_new`.
- An asset keeps the wildcard that first found it. `assets_found` is recomputed when a recon ends and counts
  hosts only, so a new wildcard on a known apex starts near zero.
- "Active" is computed (rule open and program active), never stored.

## Pitfalls

- **A rule write and an asset write do not lock each other.** Ingestion reads the rules at its start and again
  at its end (`Reclassify`), the CT feed with each name. What is left is a rule committed in the instant
  between that read and the commit: the status stays old until the next rule write, restart or upsert.
- `inventory.Refresh` declares with source `scopesextractor` on a synced program, even for a local rule.
- Public suffixes are not checked: `*.co.uk` is accepted as an apex.

## Tests

| Guarded by | Invariant |
|---|---|
| `classify_test.go` | label and segment boundaries, exclude first, a network excluded inside another, what a `url_prefix` reaches |
| `rule_test.go` | platform values to rules, the untracked reasons |
| `scopesextractor_test.go` | an answer that cannot be trusted is refused |
| `sync_test.go` | entries gathered by program |
| `sync_integration_test.go` | idempotence, local rules kept, the untracked list, archive and return, the refusal and what it counts |
| `sync_wiring_integration_test.go` | with `Refresh` and `Reschedule` as `serve` wires them: scope, dates and recons follow a pass. A failed pass changes nothing, two at once |
| `internal/inventory/refresh_integration_test.go` | what `Refresh` declares, dates that move with the rules, whose auto-scan setting wins, `RefreshAll` queues nothing, `SyncSchedule` over a pause and a return |

Not tested: a rule committed between the last read of an ingestion and its commit.
