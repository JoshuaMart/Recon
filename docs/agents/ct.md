---
description: The certificate feed's reader and writer, its cache and ceiling, and the CT lane end to end.
---

# Certificate Transparency

How `internal/ct` turns the certstream feed into candidates, and how `internal/runs` probes them. What it is
for: [Certificate Transparency](../guide/certificate-transparency.md).

## Reader and writer

The reader is `stream.go` and `match.go`, the writer `writer.go`, behind the guards of `guard.go` and
`cache.go`. `counters.go` holds what both count.

```mermaid
flowchart LR
  WS[websocket] --> R[read: parse, match,<br/>count, in memory]
  R -->|channel, queueSize| W[write: one goroutine]
  W -->|one transaction per name| DB[(PostgreSQL)]
  W -->|every 30 s| F[Flush counters]
  W -->|every ct.reload| L[LoadApexes]
```

**The reader never touches the database.** The feed carries every public certificate, and a reader that waits
loses it. A match that finds the channel full is dropped and counted. Any new work on a match goes in `claim`,
not in `read` or `matches`.

The writer also flushes and reloads, on a 30 second tick, so a reload lands up to 30 seconds after `ct.reload`.
`mu` guards everything the two share. It is never held during a query.

A message over `maxMessage` is a read error: it closes the connection, which then reconnects. The backoff goes
from 1 second to 1 minute, and starts over after a connection that lasted a minute. A feed that accepts a
connection and does not answer is given up after `handshakeTimeout`.

## Matching

`Index.Match` (`match.go`) climbs label boundaries from the name to the apexes. Never replace it with a suffix
test: `t.com.evil.com` must not match `t.com`. It returns **every** apex on the way, so nested wildcards and
two programs all match. The name is made canonical only after a match, because the walk runs on every name of
every certificate.

Two apexes of the same program give two targets for one name. The key of `claim` is `(program, name)`, so the
second one is a cache hit.

## The guards, in order

`claim` calls `admit`, then `writeName`, then `done`.

| Guard | Detail |
|---|---|
| cache | `cache.go`, two generations: a key is remembered for one to two hours. It is recorded only once written, so a failed write is retried by the next sighting |
| ceiling | `ct.max_per_hour` per program and clock hour. A refused name is counted once and **not** cached |

- **The cache saves writes, it guarantees nothing.** The unique key on assets does.
- **The ceiling is taken before the name is looked up, and given back for a known one** (`giveBack`): it
  bounds what a program gains. An excluded name keeps its place, since it is stored. The session counter
  `matched` counts every name written.
- The cache also holds the keys that count names per apex (`n|` and `w|` prefixes), separate from the claim
  keys (`p|`).

## Writing a name

`writeName`, in one transaction per name and program:

1. The program's state and rules are read in the transaction, not with the apexes: a pause or an exclusion holds
   at once. Then `Upsert`. It is not a sighting: a certificate does not move
   `last_seen`.
2. Not `in_scope`: kept, and left there.
3. Known: only an `archived` name goes on, brought back to `candidate`. A known candidate, or an inactive
   name, is left as it is and does not enter the lane.
4. `EnterCTLane`: `ct_lane` set, `resolve` due now without jitter, backoff at zero.

`first_seen` is kept when a name is brought back. The candidate curve gives up by age, so a revived name is
archived at the end of its curve, after 4 to 5 days rather than two weeks.

## The lane

`asset_current.ct_lane` is the whole mechanism: it moves a host from the verification queries (`NOT ct_lane`)
to their CT twins in `db/queries/ct.sql`. **Any new query that picks due hosts must choose a side**, or the
host is probed twice, or never.

```mermaid
stateDiagram-v2
  [*] --> lane: EnterCTLane
  lane --> lane: resolve, still a candidate
  lane --> lane: resolve ok, full due within 5 min
  lane --> [*]: a full ran and it is no longer a candidate
  lane --> [*]: archived at the end of its curve
```

- **Entry works with verification off.** `enqueueDue` runs on every pass for the lane, and `candidate` runs are
  claimed on `serve` whatever the runner ([Runs](runs.md)).
- **Counting is that of verification.** Ingestion treats a `candidate` run as a verification: explicit targets,
  failures count, due dates move.
- **Exit is `LeaveCTLane`, in the ingestion transaction**, over the run's *targets*. A host the full did not
  reach was not checked at the transaction's time, and stays: with verification off, nothing else would scan
  it.
- **A pause clears the due dates, not the lane.** Once the program is active again, the host is due for a
  `resolve` within 15 minutes, at the start of its curve.

`ctLane` (`internal/runs/report.go`) enqueues the notification before the hosts leave, since `CTLiveServices` reads
`ct_lane`. It keeps only services answering HTTP **and** seen since the run started: a service left from an
earlier life of the name must not be announced.

## Coverage and sessions

| Table | One row is | Goes |
|---|---|---|
| `ct_session` | one connected period, so a gap reads as a gap | never. A row left open is closed at the next start |
| `ct_apex` | one watched wildcard, counted since it is watched | when the wildcard leaves the set, so a gap in watching is not read as coverage |

- `LoadApexes` flushes before it deletes `ct_apex` rows, or the counts in memory would land on no row.
- `Flush` with no session open drops the session counters. What the writer finishes between two connections is
  written, but counted nowhere.
- `Connected` means that the websocket is open. A feed that is connected and silent reads as healthy.

## Tests

| File | Guards |
|---|---|
| `internal/ct/match_test.go` | label walk, wildcard names, message format |
| `internal/ct/stream_test.go` | a silent feed is given up |
| `internal/ct/guard_test.go` | failed write retried, cache expiry and bound, overflow and coverage counted per name |
| `internal/ct/feed_integration_test.go` | what a name becomes: entry, exclusion, ceiling, revival, a living name left alone, a rule and a pause between two reloads, one failed write among several; coverage, the switch per wildcard, the reload |
| `internal/ct/loop_integration_test.go` | the loop against a local websocket: bad messages, reconnection, sessions, dropped matches, message size, counters written at shutdown |
| `internal/runs/ct_integration_test.go` | the lane with verification off up to the notification, an unreached host kept, a name that never answers |

The two integration files of `internal/ct` share `newFeed`; `sees` goes through `Handle`, which matches and writes
in one go. No test: the growth of the reconnection backoff, the writer's 30 second tick.
