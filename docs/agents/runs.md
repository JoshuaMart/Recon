---
description: The run queue, slots, deadlines, recovery, job tokens, and how a report is taken.
---

# Runs

How `internal/runs` queues FastRecon runs, starts them, and closes them. What it is for:
[Runs and runners](../guide/runs.md). What a report becomes: [Ingestion](ingestion.md).

| File | Holds |
|---|---|
| `scheduler.go` | the pass, the claim, a run on `serve` |
| `queue.go` | what puts a run in the queue |
| `request.go`, `report.go` | what a run asks FastRecon, and what its report closes |
| `inbox.go` | the reports of jobs, stored then written |
| `reach.go` | the wait for the callback address before the first job |
| `closing.go` | every ending without a report, and the message of a recon |
| `runner.go` | the `Serve` client |
| `remote.go`, `scaleway.go`, `token.go` | runs as jobs, the platform's API, the tokens |

## One pass

`Scheduler.Pass` (`scheduler.go`) does everything, every 5 seconds, in this order. An error ends the pass, so a
step that fails also skips the ones after it.

```mermaid
flowchart TD
  T[timeOut: close overdue runs, stop their jobs] --> A[archiveStale: a lifecycle duty, runs even with verification off]
  A --> D[DropStrandedRuns: close what a pause left queued]
  D --> C["enqueueDue, CT lane: always"] --> V["enqueueDue, verification: if enabled"]
  V --> J["claim on scaleway: recon, verification (StartJobs)"]
  J --> W[watchJobs: once a minute, if Jobs is set]
  W --> S["claim on serve: candidate, plus recon and verification without StartJobs"]
```

Each claimed run gets a goroutine. `State` and `Stop` do not: `Pass` calls the Scaleway API itself, one job after
the other, so a slow API delays the whole queue, CT candidates included.

## The queue

The `run` table is the queue. The due dates on hosts are the backlog behind it: verification and candidate
runs are cut from them, `verification.batch` hosts at a time. `enqueueDue` does both: `verificationHosts` and `candidateHosts` give it the
queries of their side, and `next` picks the stage.

| Invariant | Held by |
|---|---|
| one recon queued or running per wildcard | unique index `run_wildcard_active` |
| one verification, one candidate run, **over all programs** | `run_verification_active`, `run_candidate_active`, unique on the kind alone |
| a paused or archived program starts nothing | `ClaimQueuedRun` joins on `state = 'active'` |
| candidates first, then `queued_at` | the `ORDER BY` of `ClaimQueuedRun` |
| slots | `CountRunning` per runner, then a claim: not atomic, so one scheduler only |

| Side | Stage taken | Why |
|---|---|---|
| verification | the one with the oldest due host (`ResolveFirst`), `full` on a tie | with `full` always first, a backlog of candidates hardly moves: each batch that answers brings fulls due over 5 minutes, and one is enough to hold the next batch |
| CT lane | `full`, then `resolve` | the `full` is what finds something, and its value is in the minutes |

Targets are frozen when the run is queued. The rules are not: `request` reads them again when it starts, so an
exclusion added meanwhile is sent to FastRecon, and a recon whose rule was closed fails.

- **A queued run has no deadline.** With the two global indexes, a verification or candidate run queued for a
  program that is then paused would hold that kind for every program: `DropStrandedRuns` closes it at the next
  pass. A recon only holds its own wildcard, and waits.
- **A program waits after a failed verification or candidate run** (`WaitingPrograms`): 1 minute, doubled at each
  failure in a row, 30 at most, per kind. The due dates do not move, so the failures are read from the `run`
  table. Without it, the next pass queues the same run. A run that never started does not count.

## Closing a run

Every ending goes through a query guarded by `state = 'running'`: the first one wins, the others change zero
rows. Check that count before announcing anything, as `fail` does. A shutdown cancels a call to
`serve`, never the write that records its end, nor the start or the stop of a job: the platform may have taken
the start, and nothing would stop the job of a closed run later (`context.WithoutCancel`).

| Ending | By |
|---|---|
| `succeeded` | `FinishRun`, in the ingestion transaction |
| `failed` | `fail`: runner error, refused report, job failed, report that never goes in |
| `failed` at startup | `Recover`: runs left `running` **on `serve` only** |
| `timed_out` | `TimeOutRuns`, past `deadline` (claim + `fastrecon.timeout` + `deadlineMargin`), unless the report is here |
| back to `queued` | `RequeueRun`, when `serve` answers `429` |

A recon that ends any of these ways also writes its notification, in the same transaction. A `serve` call gives
up 5 minutes after the budget, before the deadline: in practice only jobs time out.

## Serve and Scaleway

`Runner` is synchronous and returns the report. `Jobs` starts, reads and stops something that lives elsewhere.

| | `serve` (`execute`) | `scaleway` (`startJob`) |
|---|---|---|
| Targets | in the request body | fetched from `/runs/{id}/targets` |
| Report arrives | as the response | on `/runs/{id}/report`, stored by `Receive` |
| Report size | `maxReport` in `runner.go`, 512 MB | `maxReport` in `internal/api/jobs.go`, 64 MB |
| Ingestion fails on our side | the run fails, the report is lost | the run stays `running`, the copy is tried again |
| Process restarts | run failed | run kept, still watched |
| Busy | `429`, back to the queue | no such answer: a refused start fails the run |

`Jobs` is set as soon as the Scaleway settings are, and the `/runs/` routes are always served. Only `StartJobs`
follows `runner.provider`. So a job started before a switch to `serve` finishes normally.

### The ports of a run

`firstPorts` sends `discovery.first_ports` and, for a `full`, the ports its targets have a service on that is not
archived (`KnownPorts`).

- **Without the known ports, a service outside the four would stop being measured**: its host looks silent.
- FastRecon takes one list for the whole run, so a silent target is asked for the known ports of the others too.
- **Always sent, even empty**: empty turns the first pass off, while leaving it out means FastRecon's own default.
- A FastRecon older than the option refuses the run (`400` on `serve`, exit 1 for a job): it is updated first.

### Starting a job

`JobArgs` puts the **whole** invocation in arguments. Two facts about the platform decide it:

- a start's arguments replace the definition's, so a `-d` left on it can never pin a run;
- an update replaces the definition's whole environment and would wipe the source keys, so Recon never updates
  it.

`redact` hides the tokens from the log. Any new argument carrying a secret must go through it.

**No job starts before `CallbackURL` has answered once** (`reachable`). A reverse proxy only routes to Recon after its
health check, some 10 seconds after a restart, and a job started before gets a 404 for its targets: its run is lost.

- The check calls the route a job calls first, without a token: only Recon refuses that with a `401`.
- **It gives up after 2 minutes and starts the jobs**: some networks do not let a host call its own public address.
- Runs stay `queued` meanwhile. Those on `serve` do not wait.

A restart during a job is for FastRecon to outlast: it asks again for the targets, and posts the report again, on a 404
that is not JSON as on a 5xx. Recon asks it for 8 more posts, over 1 to 2 minutes. **So the job routes answer their own
404 in JSON**: in another type, it would be retried for nothing.

The job's ID is recorded after the start. If that write fails, the job is stopped and the run failed. If the
process dies in between, the run has no ID: nothing can watch or stop its job, but its report is still taken
until the deadline.

### Watching

Only `failed`, `canceled` and `interrupted` close a run. A job that succeeded is left alone, as its report may
still be on its way, and so is an unknown state: the deadline covers both. A truncated report is delivered, then
FastRecon exits with 2, which the platform calls a failure: the guard on `running` makes it harmless.

## Run tokens

`Tokens` (`token.go`) signs `purpose.run.expiry` with a key derived from `api_key`. Nothing is stored:
changing `api_key` ends every token in flight, and their reports are lost.

- The purpose is signed: a targets token cannot post a report.
- They travel in headers, never in a URL, which ends up in access logs.
- `jobAuth` checks the token before reading the run, and answers every failure alike.
- The report token outlives the deadline by `runner.grace`, but the run does not. Past the deadline, the
  sweeper closes the run and a valid token gets a `409`.

## Taking a report

`ingest` is shared by both runners. In one transaction: `LockRunningRun` (`FOR UPDATE NOWAIT`), the inventory
writes, `FinishRun`, the wildcard's date, the CT lane, the notification.

**A job is answered before its report is written** (`inbox.go`). FastRecon keeps a tenth of its budget for the
delivery, 3 minutes for 30, and a large perimeter takes longer to write.

```mermaid
flowchart LR
  J[job] -->|POST| R[Receive: parse,<br/>compress, store] -->|202| J
  R -->|wake| W[WriteReports:<br/>one at a time]
  W -->|ingest| D[(inventory)]
  W -->|failed| T[tried again later<br/>from the copy]
```

| Case | Answer to the job |
|---|---|
| stored | `202` |
| a second copy, before, during or after the writing | `409` at once |
| run closed meanwhile | `409` |
| unreadable, or `domain` where `targets` was expected | `400`, and the run fails |
| our own error while storing | `500`, and the run stays `running` |

FastRecon retries on a 5xx, a 429 or a transport error, never on another 4xx.

- **`run.reported_at` is what keeps the run open**, and not the row of `run_report`. `TimeOutRuns` waits on the row of the
  run and reads that row again: it would not see a row added elsewhere meanwhile.
- **A job that posted its report can still be called failed**: FastRecon ends with a code for an incomplete scan.
  `RunningJobs` and `watchJobs` leave a run with a report alone.
- **The attempt is counted before it is made** (`ClaimReport`), so that a report that takes the process down is not tried
  forever. A shutdown gives it back (`ReleaseReport`).
- `NOWAIT` turns a copy away instead of having it wait behind the writing.
- The run keeps its slot until its report is written: that is what slows the starts when the writing does not follow.

## Tests

| File | Guards |
|---|---|
| `runs_integration_test.go` | what a recon asks, writes, dates and announces; the helpers of the package's other files |
| `queue_integration_test.go` | requeue on busy, why a recon is refused, the rules read at the start, a paused program, candidates first, the wait after failures, one ending per run, a shutdown, recovery |
| `jobs_integration_test.go` | start, the wait for the callback, slots, a job refused or not recorded, tokens out of the log, the watch, restart, switch back to `serve`, deadline, a shutdown during a start or a stop |
| `reports_integration_test.go` | the job routes: a report stored then written once, copies, what cannot end a run whose report is here, our own error then another attempt, giving up, a shutdown during the writing, a report that cannot be used, the size limit, tokens, runs that are not a job's |
| `runner_test.go` | the `serve` client: request, busy or failed, a report over the limit |
| `scaleway_test.go`, `token_test.go` | request shape, states, a refused stop, definition check, arguments and redaction, token binding |

`eventually` waits for a state, `holdRunner` keeps a run on `serve` open. No test: a process that dies between a
job's start and its record.
