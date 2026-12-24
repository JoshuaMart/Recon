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
runs are cut from them, `verification.batch` hosts at a time, `full` before `resolve`. `enqueueDue` does both:
`verificationHosts` and `candidateHosts` give it the queries of their side.

| Invariant | Held by |
|---|---|
| one recon queued or running per wildcard | unique index `run_wildcard_active` |
| one verification, one candidate run, **over all programs** | `run_verification_active`, `run_candidate_active`, unique on the kind alone |
| a paused or archived program starts nothing | `ClaimQueuedRun` joins on `state = 'active'` |
| candidates first, then `queued_at` | the `ORDER BY` of `ClaimQueuedRun` |
| slots | `CountRunning` per runner, then a claim: not atomic, so one scheduler only |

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
| `failed` | `fail`: runner error, refused report, job failed |
| `failed` at startup | `Recover`: runs left `running` **on `serve` only** |
| `timed_out` | `TimeOutRuns`, past `deadline` (claim + `fastrecon.timeout` + `deadlineMargin`) |
| back to `queued` | `RequeueRun`, when `serve` answers `429` |

A recon that ends any of these ways also writes its notification, in the same transaction. A `serve` call gives
up 5 minutes after the budget, before the deadline: in practice only jobs time out.

## Serve and Scaleway

`Runner` is synchronous and returns the report. `Jobs` starts, reads and stops something that lives elsewhere.

| | `serve` (`execute`) | `scaleway` (`startJob`) |
|---|---|---|
| Targets | in the request body | fetched from `/runs/{id}/targets` |
| Report arrives | as the response | on `/runs/{id}/report`, handled by `Deliver` |
| Report size | `maxReport` in `runner.go`, 512 MB | `maxReport` in `internal/api/jobs.go`, 64 MB |
| Ingestion fails on our side | the run fails, the report is lost | answers 500, the run stays `running`, FastRecon posts again |
| Process restarts | run failed | run kept, still watched |
| Busy | `429`, back to the queue | no such answer: a refused start fails the run |

`Jobs` is set as soon as the Scaleway settings are, and the `/runs/` routes are always served. Only `StartJobs`
follows `runner.provider`. So a job started before a switch to `serve` finishes normally.

### Starting a job

`JobArgs` puts the **whole** invocation in arguments. Two facts about the platform decide it:

- a start's arguments replace the definition's, so a `-d` left on it can never pin a run;
- an update replaces the definition's whole environment and would wipe the source keys, so Recon never updates
  it.

`redact` hides the tokens from the log. Any new argument carrying a secret must go through it.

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

| Case | Answer to the job |
|---|---|
| taken | `200` |
| a second copy, during or after the first | `409` at once, without reading the inventory |
| run closed meanwhile | `409` |
| unreadable, or `domain` where `targets` was expected | `400`, and the run fails |
| our own error | `500`, and the run stays `running` |

FastRecon retries on a 5xx, a 429 or a transport error, never on another 4xx.

- **`NOWAIT` is the point.** Waiting would make a retry redo the ingestion once the lock is free.
- **`timeOut` does wait on that lock.** A report being ingested when its deadline passes is kept, and the pass
  blocks until it commits.
- **The time to ingest is bounded by the job.** It hangs up after `runner.report_timeout`, or when FastRecon's
  own delivery budget ends (10% of `fastrecon.timeout` by default, so 3 minutes for 30). The write is then
  rolled back.

## Tests

| File | Guards |
|---|---|
| `runs_integration_test.go` | what a recon asks, writes, dates and announces; the helpers of the package's other files |
| `queue_integration_test.go` | requeue on busy, why a recon is refused, the rules read at the start, a paused program, candidates first, the wait after failures, one ending per run, a shutdown, recovery |
| `jobs_integration_test.go` | start, slots, a job refused or not recorded, tokens out of the log, the watch, restart, switch back to `serve`, deadline, a shutdown during a start or a stop |
| `reports_integration_test.go` | the job routes: one ingestion per report, a copy during it, our own error then a retry, a report that cannot be used, the size limit, tokens, runs that are not a job's |
| `runner_test.go` | the `serve` client: request, busy or failed, a report over the limit |
| `scaleway_test.go`, `token_test.go` | request shape, states, a refused stop, definition check, arguments and redaction, token binding |

`eventually` waits for a state, `holdRunner` keeps a run on `serve` open. No test: a process that dies between a
job's start and its record.
