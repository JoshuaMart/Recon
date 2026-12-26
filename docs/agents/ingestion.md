---
description: From a FastRecon report to rows, qualification, normalization, deduplication, changes, and the transaction around them.
---

# Ingestion

`internal/ingest`, on top of the `Writer` of `internal/inventory`, with `internal/canon` and
`internal/enrich`. What it is for: [Discovery](../guide/discovery.md) and
[Verification](../guide/verification.md). The state machine it feeds is in [Lifecycle](lifecycle.md).

## Pipeline

```mermaid
flowchart TD
  R[report] --> P{schema 1.x, and the<br/>input the run expects?}
  P -->|no| B[refused]
  P -->|yes| H[each host] --> C{canonical, first time,<br/>in the perimeter?}
  C -->|no| X[counted, skipped]
  C -->|yes| Q[qualify dns, tcp]
  Q --> A[host and address assets]
  A --> O[observe: normalize,<br/>compare, change]
  O --> S[settle: counters,<br/>lifecycle, due dates]
  S --> V[services: the same<br/>on http]
  V --> T[render due if new or moved]
```

**The scanner is not trusted.** Outcomes are derived from the data (`qualify.go`), never read from a label.
The perimeter is the apex for a recon, the target list for a verification or a candidate run. A service's host
is the host being ingested, never a field of the payload. `tech` is ignored
([P4](../guide/principles.md#p4-one-producer-per-value)).

| File | Holds |
|---|---|
| `report.go`, `normalize.go` | the report's shape, the payloads stored from it |
| `qualify.go`, `signature.go` | outcomes, dead origin pages |
| `ingest.go` | the pass over a report, its perimeter, the rules read again |
| `host.go`, `service.go` | one host with its addresses and sweep, then its ports |
| `record.go` | observations, changes and settling, with their counts |

`Parse` drops escaped NULs before decoding: PostgreSQL stores none, and one in a page title or a certificate
would cost the whole report.

## Qualification

`ok` means the target is there, `fail` that it answered with an absence, `error` that nothing conclusive was
obtained. Only `fail` can lead to a death.

| Layer | `ok` | `fail` | `error` |
|---|---|---|---|
| dns | live, or a name without address | `nxdomain` | the zone's wildcard, a resolver error, a doubtful `nxdomain` |
| tcp | a port open | every port refused | timeouts, or nothing known |
| http | an answer | a dead origin page, or a known port refused by a clean sweep | port open without HTTP, port not seen |

- **A recon drops a name that is `fail` and unknown** (`holdDead`, `Nonexistent`): it writes nothing of it. Known, the
  name is observed as any other. A doubtful `nxdomain` is `error`, so its name is kept.
- **A degraded run does not always doubt its `nxdomain`** (`doubtsAbsence`). `resolvers_unvalidated` does, and so does a
  code Recon does not know. `wildcard_zones_capped` does not: every large perimeter has it, and an unchecked zone can
  only make a name that does not exist look live.
- A host listed as `discovered` without a reason was not reached. Nothing is observed. In a verification its
  date still moves, as for a target missing from the report, or it would be due again at once.
- "Name without address" is `ok`: a recon makes such a host `active`, not a candidate.
- FastRecon counts refusals per host, not per port. A known port is `fail` only if every port that is not
  open was refused, and if the run swept it. Behind a CDN only 80 and 443 are swept.
- **A silent host was not asked for every port** ([first ports](runs.md#the-ports-of-a-run)). Nothing depends on it:
  all its probes timed out, so its sweep is `error`, and its ports are carried.
- **A run cut short (`truncated_by_timeout`) closes nothing**: it left ports out, and does not say on which hosts. Its
  refusals are `error`, and the ports it did not see are carried. What it found open counts.
- **Above `maxTrustedPorts` open ports, an open port proves nothing**: something in front accepts every connection. Only
  a port that answers over HTTP creates a service (`trusted`). A known service that is neither `inactive` nor `archived`
  is measured as anywhere, and a dead one does not come back for being open. `too_many_ports` counts these hosts.
- Dead origins come from `verification.dead_origins`.

## Observe

`Writer.Observe` compares outcome and data with the last observation of the same asset and layer, in SQL, as
`jsonb`.

| Result | Written |
|---|---|
| same | `last_confirmed_at` and `last_producer_version` on the existing row |
| first one | a row, no change |
| different | a row, `last_changed`, and what `recordChange` derives |

The payload structs in `normalize.go` **are** the comparison. Response time and content length are left out,
sets are sorted, chains (`cname`, `redirects`) keep their order, URLs lose their query.

- **Adding or renaming a field in a payload makes the next observation of every asset differ**: one
  `http_changed` or `dns_changed` each. Use `omitempty`, and expect the wave for what is present.
- `tcp` changes only compare open ports. A port known to be open that a sweep cannot speak for (the outcome is
  `error`, or the port was not swept) is carried in `unseen_ports` (`carryPorts`), so losing it and finding it
  again are not changes. On a host that answered, a port that is missing is closed. A shift between refused and filtered counts writes a row and moves
  `last_changed`, with no change.
- Values that rotate on the target's side (addresses in DNS, a title with a date) defeat the deduplication.

## Current state

- Writing order in `service`: observe, settle, `SetHTTPCurrent`, then the render trigger, which only takes a
  service whose `http_state` is set.
- `SetHTTPCurrent` runs only when HTTP answered. A service whose port closed keeps its last status and title:
  read `lifecycle` to know whether it is still there. A service that never spoke HTTP has no address, ASN or
  CDN.
- `SetDNSCurrent` rewrites addresses and ASN on every observed pass, and `cdn` only when a sweep ran: a
  `resolve` pass knows nothing of it.
- `last_seen` moves on an `ok` of the `dns` layer, from any run: `Sighting` on an upsert, `SeeAsset` in a
  verification. A name that is gone was not seen.
- When a verification leaves a host `inactive`, `followHost` takes its services with it. Its URLs are not
  followed. A recon never does: it can see an `inactive` host answer, and leaves its state to verification.
- No observation is written on a declared URL's `http` layer. Only its renders are.

## Transaction and locks

`Scheduler.ingest` in `internal/runs/report.go` opens **one transaction for the whole report**: rows,
end of the run, the wildcard's date, the notification. An error on one host drops the report.

- `LockRunningRun` takes the run row `NOWAIT`. A second copy of the report, or a run already timed out, is
  answered with `ErrRunClosed` before any work.
- One `now` serves the whole report, so its changes share their timestamp: order by `at`, then `id`.
- There is no lock on the program. `Ingest` reads the rules again at its end, and classifies the program again
  when they moved ([Scope](scope.md)).
- Rows are locked in report order. Two reports of one program that share addresses, or a report and a sync, can
  deadlock. PostgreSQL then aborts one of them: the report of a job is written again later, that of a run on `serve` is lost.

A recon never counts a failure and never moves an asset toward a death: `Settle` takes `Verify: false`
([P1](../guide/principles.md#p1-absence-of-proof-is-not-proof-of-absence)).

## Mentions

`DeclareMentions` (`internal/inventory/mentions.go`) declares the hosts that certificates and pages name. It is a loop
of its own (`followInventory`), not a step of the ingestion.

- **It reads `asset_current`, not the reports**: `cert_names`, `external_hosts` and `redirect_hosts`. So a new wildcard
  finds what was seen before it, and a report or a render is never slowed.
- `MentionedHosts` only narrows: names under a wildcard in force of an active program, not known yet, from assets
  that are not archived. **The classifier decides the scope**, exclusions included.
- **An excluded name is stored nowhere, so it comes back at each pass.** It is told apart before any transaction, and
  the query has no limit: with one, excluded names would fill it and hide the others.
- **One transaction per host**, as for a certificate name. Several would take locks in another order than a report,
  and PostgreSQL would drop one of the two.
- The names are written by the target: each certificate or page gives `mentionsPerAsset` at most.

## Canonical names

Every key and comparison goes through `internal/canon`.

| Function | Notable |
|---|---|
| `FQDN` | punycode, no trailing dot. Accepts `_` and `r3---sn-x`, refuses addresses, single labels and a last label that is a number (`10.0.0.1-10.0.0.9`) |
| `Wildcard` | only `*.name`. Any other `*` is refused |
| `Prefix` | host bits are cleared, IPv4-mapped IPv6 becomes IPv4 |
| `URL` | http and https only. No credentials, query, fragment, default port or trailing slash. Refuses an IPv6 zone |
| `Endpoint` | the scheme, host and port of a canonical URL, the default port filled in |

Changing one of them changes keys: existing rows keep the old form and duplicates appear.

## Enrichment

`internal/enrich` reads GeoLite2 files under `geoip_dir`, opened once at startup: new files need a restart.
A nil `*GeoIP` is valid and answers nothing. A host takes the values of its **first address that is known**, in
sorted order, so the choice is stable.

## Tests

| Guarded by | Invariant |
|---|---|
| `qualify_test.go` | the outcome of every status, reason and sweep, and which answers are a dead origin |
| `normalize_test.go` | what each layer keeps, sorts and drops, and which ports are carried as unseen |
| `ingest_test.go`, `report_test.go` | the perimeter of each kind of run, another schema major refused, which escapes `dropNUL` removes |
| `canon_test.go`, `geoip_test.go` | canonical forms; a missing or damaged file, and lookups where the files are present |
| `internal/inventory/inventory_integration_test.go` | `asset` and `asset_current` agree after each write, two writers of one asset, what moves `last_changed` |
| `internal/inventory/mentions_integration_test.go` | which names are declared, for which program, nothing from an exclusion, a pause, a closed rule or an archived asset |
| `internal/inventory/declare_integration_test.go` | the lineage of a declared URL, addresses, a bad entry writes nothing |
| `internal/runs/runs_integration_test.go` | an identical or noisy report writes nothing, changes, degraded runs, names that do not exist |
| `internal/runs/ingestion_integration_test.go` | a NUL, a garbled or repeated host, a recon that measures no absence and takes no service down, first dates, sightings, only a new answer is rendered, a rule written meanwhile |
| `internal/runs/verification_integration_test.go` | targets only, a resolve keeps the CDN |
| `internal/runs/verification_ports_integration_test.go` | unswept and unseen ports, first ports, a run cut short, a port closed on a healthy host, a host open everywhere |
| `internal/runs/jobs_integration_test.go` | a second copy is turned away |

`internal/runs/verification_integration_test.go` holds the helpers of the verification tests: `world` answers the
runs, `pass` moves the clock to the next due date. Call `serviceUp` before testing what becomes of a service.

Not tested: two reports at once, the choice among several addresses in `GeoIP.First` (no writer of MMDB files is
a dependency).
