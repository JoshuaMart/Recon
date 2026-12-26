---
description: What starts a scan, where it runs, how long it may last, and how to set up Scaleway.
---

# Runs and runners

Recon never scans by itself. Each scan is a **run**: one call to FastRecon, for one program, with its state,
its error and its counts on the **Runs** screen.

## Three kinds

| Kind | Scans | Started by | At once |
|---|---|---|---|
| Recon | one wildcard, from enumeration to HTTP | you, or auto-scan | one per wildcard |
| Verification | up to `verification.batch` (500) known hosts, DNS only or in full | their due dates, when `verification.enabled` is on | one in all |
| CT candidates | the names certificates brought, DNS only or in full | the [certificate feed](certificate-transparency.md) | one in all |

Runs wait in one queue, oldest first, with CT candidates always ahead. Recon looks at the queue every five
seconds.

## Where a run executes

A **runner** is the place FastRecon runs in.

| | `serve` (default) | `scaleway` |
|---|---|---|
| FastRecon is | a service of the stack | a Scaleway Serverless Job, one per run |
| Targets see | your server's address | Scaleway's addresses |
| Takes | everything | recon and verification |
| Runs at once | `fastrecon.slots` (1) | `runner.slots` (4) |
| A restart of Recon | interrupts the run | the job goes on, and its report is still taken if Recon is back within a minute |

**CT candidates always run on `serve`**, even with `scaleway`: a job takes tens of seconds to start, for a
probe of a few seconds whose value is in the minutes.

One FastRecon service does one run at a time. Raising `fastrecon.slots` without adding instances behind
`fastrecon.url` gains nothing: the extra runs are refused and go back to the queue.

## States

```mermaid
stateDiagram-v2
  [*] --> queued
  queued --> running: a slot is free
  running --> queued: FastRecon is busy
  running --> succeeded: report written
  running --> failed: refused, error,<br/>job failed or interrupted
  running --> timed_out: deadline passed
```

- **A recon that fails is not retried.** You get a message, and its wildcard keeps its old recon date.
- **A verification or CT run that fails is tried again**, as its hosts are still due: after 1 minute, then
  twice as long at each failure in a row, 30 minutes at most. The other programs do not wait for it.
- **A queued recon of a paused program waits** until the program is active again. A queued verification or CT
  run is closed as failed, and its hosts get new dates with the program.
- **A run cannot be cancelled** from Recon.
- **A job's report is stored as it arrives, then written.** The run stays `running` meanwhile: seconds for most, a few
  minutes for a perimeter of thousands of live hosts. Neither its deadline nor a restart ends it any more. A writing
  that fails is tried again from the copy, five times over a quarter of an hour, without scanning again.

## How long a run may last

| Limit | Value | Then |
|---|---|---|
| FastRecon's own budget | `fastrecon.timeout` (30m) | it stops there and sends what it has |
| The run's deadline, until its report arrives | the budget plus 10 minutes | the run is `timed_out`, its job is stopped, a late report is refused |
| The job's timeout, set at Scaleway | more than the budget plus 5 minutes | Scaleway kills the job, with no report |

## Setting up Scaleway

```mermaid
sequenceDiagram
  participant R as Recon
  participant S as Scaleway
  participant J as FastRecon job
  R->>S: start the job, with this run's arguments
  S->>J: start
  J->>R: fetch the targets (verification only)
  J->>R: post the report
  R->>S: every minute: is it still alive?
```

**1. Create the job definition**, once. Recon starts it and never edits it.

```sh
scw jobs definition create \
  name=fastrecon \
  project-id="$PROJECT_ID" \
  image-uri=ghcr.io/joshuamart/fastrecon:main \
  cpu-limit=1000 memory-limit=1024 local-storage-capacity=1024 \
  job-timeout=45m \
  retry-policy.max-retries=0 \
  environment-variables.FASTRECON_ENVIRONMENT=serverless-job \
  environment-variables.CHAOS_API_KEY=...
```

- **No retries.** Scaleway would start a second scan each time a job ends with an error code.
- **No arguments needed.** Recon sends them all with each run, and they replace the definition's.
- **The source keys go here.** `scw jobs definition update` replaces the whole environment: pass every
  variable each time, or the missing keys are lost without an error.

**2. Create an IAM key** allowed to read, start and stop Serverless Jobs.

**3. Fill in `.env`**, then `make up`.

| Variable | Is |
|---|---|
| `RUNNER_PROVIDER` | `scaleway` |
| `RUNNER_REGION` | the job's region, such as `fr-par` |
| `RUNNER_JOB_ID` | the definition's ID |
| `RUNNER_SECRET_KEY` | the IAM secret key |
| `RUNNER_CALLBACK_URL` | where a job reaches Recon. Empty: the public URL |

When it starts, Recon calls this address and waits for its own answer before it starts a job, 2 minutes at most. A
warning in the log says that it did not get one.

The callback must be `https`, as the run's credentials travel with each call. To try it from your machine,
open a tunnel (`cloudflared tunnel --url http://localhost:8080`) and give its address.

**4. Check the log.** Recon reads the definition when it starts, and logs an error if it is missing, retries,
or stops too early. It starts anyway: fix the definition before the first run.

**To go back**, set `RUNNER_PROVIDER=serve` and keep the other values until the last job has ended: Recon still
follows the jobs it started.

`runner.slots`, `runner.grace` and `runner.report_timeout` have no variable in `.env`. See
[Configuration and operations](operations.md).

Under the hood: [Runs](../agents/runs.md)
