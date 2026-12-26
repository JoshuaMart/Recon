---
description: How known hosts are probed again, what counts as a failure, the states an asset goes through, and the settings.
---

# Verification

Verification asks one question of the inventory: what still answers? It is periodic, while
[discovery](discovery.md) never is. FastRecon gets an explicit list of known hosts, so a missing answer
[means something](principles.md#p1-absence-of-proof-is-not-proof-of-absence).

```mermaid
flowchart LR
  D[hosts due<br/>in one program] --> R[FastRecon run<br/>on this list]
  R --> Q[each answer<br/>is qualified]
  Q --> S[state]
  Q --> N[next due date]
  N -.-> D
```

It is on by default in the configuration, and off in both Compose stacks until `VERIFICATION_ENABLED` is
set, because it sends traffic to every in-scope host. Names from a certificate are the exception: they are
[probed either way](certificate-transparency.md).

## Two probes

| Probe | Default cadence | What it does |
|---|---|---|
| `resolve` | 24 h | DNS only, nothing is sent to the target |
| `full` | 72 h | DNS, port scan, HTTP probe |

A run covers one program and one probe. **What has waited longest goes first**: the program with the oldest due
date, then its `resolve` or its `full`, whichever is older. One verification is queued or running at a time. Every
delay varies by ±10 %, so a batch does not come back all at once.

After a large recon, the names to resolve therefore go through first, and the hosts that answer wait for their port
scan until then.

Only names are probed, and only in scope in an active program. A service is measured by the `full` of its
host.

| A new host from | First probe |
|---|---|
| a recon that saw it resolve | the normal cadence |
| a recon that did not | `resolve` after 1 minute |
| a certificate | `resolve` at once |
| a scope rule | `resolve` within 15 minutes |
| you, by hand | `full`, first in line |

**Probe now**, on an asset, puts its host first in line for a `full`. It needs verification on.

## What counts as a failure

Only an answer that states an absence counts
([P3](principles.md#p3-a-failure-is-qualified-before-it-counts)).

| Seen | Reading |
|---|---|
| the name does not exist (`nxdomain`) | failure |
| every scanned port refused | failure |
| a known service's port closed, while every other closed port was refused too | failure of the service |
| a CDN page saying its origin is gone | failure of the service |
| timeout, filtered port, resolver error | inconclusive |
| `nxdomain` when FastRecon could not validate its resolvers | inconclusive |
| a name answered only by the zone's DNS wildcard | inconclusive |
| 403, challenge, any other error page | alive |
| the name exists without an address | alive, a mail host for instance |

Behind a CDN the edge always answers, so the page it serves for a dead origin is the only sign. By default
Recon knows Cloudflare's 521, 522, 523 and 530.

## States

```mermaid
stateDiagram-v2
  [*] --> candidate: found, never seen alive
  [*] --> active: seen alive
  candidate --> active: answers
  candidate --> archived: 14 days of silence
  active --> flapping: 1 failure
  flapping --> active: answers
  flapping --> inactive: 3 failures over 24 h
  inactive --> active: answers
  inactive --> archived: 30 days
  active --> unobservable: 3 inconclusive in a row
  unobservable --> active: answers
  unobservable --> archived: 30 days
  archived --> active: a recon sees it alive
  archived --> candidate: new certificate
```

| State | Meaning | Next probe of a host |
|---|---|---|
| `candidate` | known, never confirmed | 1 min, 5 min, 15 min, 1 h, 6 h, 24 h, then every 3 days |
| `active` | the last conclusive probe succeeded | normal cadence |
| `flapping` | failing, not yet confirmed | 15 min, 1 h, 6 h, 24 h |
| `inactive` | confirmed gone | `full` every 7 days |
| `unobservable` | nothing conclusive gets through | `full` every 7 days |
| `archived` | no longer probed, [never deleted](principles.md#p2-nothing-is-deleted) | none |

- A failing name is checked again with `resolve`, closed ports with `full`, at least 1 hour apart. Either
  way a host is `inactive` about 31 hours after its first failure.
- A service that fails while its host answers brings the next `full` of the host closer, on the same delays. It
  is `inactive` after a little more than a day.
- When a host becomes `inactive`, its services do too. When it comes back, each waits for its own answer, and an
  open port that speaks no HTTP makes its service a `candidate` again.
- A service is `unobservable` only when the port probe and the [browser](rendering.md) both get nothing,
  three times each.
- A host the run did not reach is not judged. It is tried again after 15 minutes (`resolve`) or 1 hour
  (`full`).

Every move is recorded in the [changes](notifications.md).

## Settings

| Setting | Default | |
|---|---|---|
| `verification.enabled` | `true` | |
| `verification.batch` | `500` | most hosts per run |
| `verification.resolve` | `24h` | |
| `verification.full` | `72h` | |
| `verification.dormant` | `168h` | `inactive` and `unobservable` hosts |
| `verification.archive_after` | `720h` | applies even with verification off |
| `verification.dead_origins` | Cloudflare | status codes, and text in the server header or title |

The ports scanned are `discovery.ports`, shared with recon, the [first ones](discovery.md#ports-tried-first) deciding for the
others. The candidate and flapping delays, the 3
failures, the 24 hours, the 14 days and the ±10 % are fixed in the code.

## What it refuses to do

- Look for new names: a run that reports a host outside its list has it dropped.
- Call a target dead because it stopped answering: a timeout never leads to `inactive`.
- Probe IP addresses, or anything out of scope, paused or archived.

Under the hood: [Lifecycle](../agents/lifecycle.md)
