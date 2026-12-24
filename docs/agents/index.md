---
description: Where a coding agent starts, the invariants that hold everywhere, and which page to read before touching what.
---

# For coding agents

These pages hold what the code does not say at a glance: contracts, invariants, ordering, pitfalls. What a
brick is for, and what the owner can set, is in the [guide](../guide/index.md). What is not built is in the
[roadmap](../roadmap/index.md) only.

## Read before touching

| You touch | Read |
|---|---|
| anything | [Principles](../guide/principles.md), [Architecture](architecture.md) |
| a migration, a query, a column | [Data model](data-model.md) |
| rules, matching, the ScopesExtractor sync | [Scope](scope.md) |
| a FastRecon report, observations, changes, canonical names | [Ingestion](ingestion.md) |
| the run queue, a runner, job tokens | [Runs](runs.md) |
| the certificate feed, the CT lane | [Certificate Transparency](ct.md) |
| states, counters, due dates | [Lifecycle](lifecycle.md) |
| the Fingerprinter library, versions, screenshots | [Rendering](rendering.md) |
| the query language, facets, the changes feed | [Search](search.md) |
| the outbox, alerts, health checks | [Notifications](notifications.md) |
| a route, authentication | [HTTP API](api.md) |
| `web/`, the embedded build, the CSP | [Interface](interface.md) |
| Compose, the image, CI, backups | [Deployment](deployment.md) |

## What holds everywhere

| Invariant | Because |
|---|---|
| Only a run over an explicit list of targets can move an asset toward death | [P1](../guide/principles.md#p1-absence-of-proof-is-not-proof-of-absence): an enumeration that misses a name proves nothing |
| No program, rule or asset is ever deleted | [P2](../guide/principles.md#p2-nothing-is-deleted): close, archive, never `DELETE` |
| Each value has one producer | [P4](../guide/principles.md#p4-one-producer-per-value): technologies come from the Fingerprinter, never from FastRecon's `tech` |
| Assets, observations and changes are written through `internal/inventory` | it is where scope, deduplication and changes are applied |
| A change is written in the transaction of what caused it | the feed and the state never disagree |
| Names, URLs and networks are canonicalized by `internal/canon` before they are compared or stored | two spellings of a name would be two assets |
| Data from a target is hostile: titles, headers, certificate names | it is bounded, bound as a parameter, and never rendered as markup |

## Keeping these pages true

The page and the code change in the same commit. A statement here that the code contradicts is a bug in one
of the two: find out which before relying on either.
