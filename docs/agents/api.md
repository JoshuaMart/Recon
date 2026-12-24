---
description: How requests are authenticated, how handlers answer and write, and how to add a route.
---

# HTTP API

The internals of `internal/api`. The routes and their parameters are in the
[guide](../guide/api.md). The route table itself is `Handler` in `internal/api/server.go`.

## Request path

```mermaid
flowchart LR
  Q[request] --> L[logRequests] --> M{mux}
  M -->|/api/health, /api/session| O[no authentication]
  M -->|/api/...| A[Auth.Require] --> H[handler]
  M -->|/runs/ID/targets, report| J[jobAuth] --> H
  M -->|anything else| U[internal/ui]
```

- `Deps` carries everything a handler needs. `Sync`, `Render`, `CT`, `Storage` and `Evaluate` may be nil:
  the component is not configured, and the handler must say so rather than fail.
- `/api/` is a catch-all behind the authentication, so an API path never answers the interface's page. It
  also takes a known path called with the wrong method: the answer is a JSON `404`, not a `405`. Without a
  credential, both are a `401`.
- `logRequests` logs the path at debug, without the query string.

## Authentication

| Rule | Detail |
|---|---|
| The bearer wins | with an `Authorization` header, the cookie is not looked at: a wrong key is a `401` even with a valid session |
| The session is not stored | the cookie is an expiry and its HMAC, under a key derived from the API key. Signing out clears the cookie, it does not revoke a copy. Only the expiry or a new API key ends it |
| `Secure` follows `public_url` | a local `http` instance could not hold the cookie otherwise |
| CSRF | with the cookie, any method but `GET` and `HEAD` needs an `Origin` equal to the scheme and host of `public_url`. A missing `Origin` is refused. `SameSite=Strict` is the second barrier |

**A `GET` must therefore never write.** Nothing checks its origin.

The comparison is on the exact string. A `public_url` with a default port (`https://host:443`) or a capital
letter never equals what a browser sends: reads work, every write is a `403`.

## Routes a job calls

A remote job holds two run tokens, never the API key. `Tokens` in `internal/runs/token.go` signs the
purpose, the run and the expiry, with a key derived from the API key under another label than the session's.

| Step | Answer |
|---|---|
| `jobAuth` runs first. A malformed id, a wrong token, another run's or another purpose's | the same `401`, so the route says nothing about a run |
| the run is not a job's, or it is a recon and has no target list | `404` |
| the run is no longer running, or another copy of the report is being written | `409`, nothing is ingested |
| the report cannot be read | `400`, and the run is closed as failed: FastRecon does not retry a refusal |
| the body is over 64 MiB, or the read fails | `413`, and the run stays open |

`main.go` always sets `RunJobs` and `RunTokens`, whatever `runner.provider`: a job started before a switch
back to `serve` still delivers. The rest of the contract is in [Runs](runs.md).

## Answers

- An error goes through `writeError`: a stable `error` code and a `detail` for a human. The interface shows
  `detail` as is. An unexpected error goes through `internal`, which logs it and answers without its text.
- `searchError` adds `field`, `suggest` or `position`. A refused query is always a `400`: an empty page would
  read as an empty inventory.
- What cannot be done is not an error: `queued: false` with a reason.
- A nil slice encodes as `null`. Handlers replace it with an empty one before answering.
- `/api/health` is public: it gives states. Anything that says why goes in `/api/activity`.
- A screenshot is served only when a row names its key, as a JPEG with `nosniff` and an empty CSP.

**Several answers are generated rows, sent as they are**: `current` in the asset view, triage, saved searches,
notifications, active runs. A new column in those tables is a new field of the API. A `jsonb` column is a
`[]byte` in Go, which encodes as base64: pass it through `raw`, as `currentView` does for `headers`.

## Writes

- A write of more than one statement goes through `inTx`. The function returns the status and body, and they
  are sent after the commit.
- A handler that has already answered inside `inTx` returns `errHandled`: the transaction is rolled back and
  nothing more is written.
- Read, change, write needs the row locked. `patchTriage`, `patchSavedSearch` and `patchProgram` do
  it, the last one with `FOR NO KEY UPDATE`: `FOR UPDATE` would wait for a report being ingested.
- A rule write calls `inventory.Refresh` in the same transaction, a program state change calls
  `inventory.SyncSchedule`: scope and due dates never lag behind what the answer says.
- `readJSON` refuses unknown fields and accepts an empty body. A field where `null` differs from absent is a
  `json.RawMessage` (`auto_scan` in `patchProgram`).
- Use `s.now()`: it is truncated to the microsecond, as PostgreSQL stores it.

## Cursors

Both are keysets in base64, built in `internal/search`, and newest first:

| Cursor | Ordered on | Refused when |
|---|---|---|
| search (`encodeCursor`) | first seen, asset id | it comes from another view |
| feed (`encodeFeedCursor`) | change time, change id | it is not a feed cursor |

A cursor does not hold the query: sent with another one, it silently skips. An offset would repeat or lose
rows while scans insert.

`searchExport` calls `search.Validate` before the first byte, so a bad query is still a `400`. Its CSV cells go
through `cell`, which keeps a target's title from being run as a formula. An error after
that truncates the body of a `200`, and only the log says so.

## Add a route

1. Write the query in `db/queries`, then `make sqlc`.
2. Write the handler as a method of `server`. Read ids with `pathID`: malformed and unknown both answer `404`.
3. Register it with `authed` in `Handler`. A static segment beats a parameter, whatever the order.
4. If it needs something new, add it to `Deps`, nil when not configured, and wire it in
   `cmd/recon/main.go`.
5. Test it in the integration tests with `newClient`, including the refusal.
6. Update the [guide](../guide/api.md), and `web/src/lib/types.ts` if the interface reads it.

Never add a `DELETE` on a program, a rule or an asset
([P2](../guide/principles.md#p2-nothing-is-deleted)).

## Tests

| Guarded | By |
|---|---|
| bearer, cookie, origin, tampering, expiry, key change | `auth_test.go` |
| an unknown API path is a JSON 404, not the page | `server_test.go` |
| run tokens, their purpose, the `409` on a second copy | `internal/runs/token_test.go`, `internal/runs/jobs_integration_test.go` |
| programs, rules, search, export, triage and program edits at once from two clients, a note edited, JSON columns | `programs_integration_test.go` |
| saved searches, feed, mark as seen, probe, activity | `console_integration_test.go` |

Not covered: that every route but the public ones refuses a request without a credential (only
`/api/activity` is tested), the screenshot route and its headers, `patchWildcard`, paging through a cursor
over HTTP. `TestHealthRefusesOtherMethods` expects a `405`, on a handler built without authentication or
interface: the real binary answers as described above.
