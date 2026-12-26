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

`origin` writes `public_url` as a browser does, in lower case and without the default port, since the comparison
is on the exact string.

## Routes a job calls

A remote job holds two run tokens, never the API key. `Tokens` in `internal/runs/token.go` signs the
purpose, the run and the expiry, with a key derived from the API key under another label than the session's.

| Step | Answer |
|---|---|
| `jobAuth` runs first. A malformed id, a wrong token, another run's or another purpose's | the same `401`, so the route says nothing about a run |
| the run is not a job's, or it is a recon and has no target list | `404` |
| the report is stored, to be written next | `202` |
| the run is no longer running, or its report is already here | `409`, nothing is stored |
| the report cannot be read | `400`, and the run is closed as failed: FastRecon does not retry a refusal |
| the body is over 64 MiB, or the read fails | `413`, and the run stays open |

`serve.go` always sets `RunJobs` and `RunTokens`, whatever `runner.provider`: a job started before a switch
back to `serve` still delivers. The rest of the contract is in [Runs](runs.md).

## Answers

- An error goes through `writeError`: a stable `error` code and a `detail` for a human. The interface shows
  `detail` as is.
- A step that says no returns a `refusal` (`refuse`, `badField`, `orNotFound` in `internal/api/respond.go`), and
  the handler hands any error to `fail`: a refusal answers as it says, anything else is logged and is a `500`
  without its text.
- `searchError` adds `field`, `suggest` or `position`. A refused query is always a `400`: an empty page would
  read as an empty inventory.
- What cannot be done is not an error: `queued: false` with a reason.
- A nil slice encodes as `null`: pass it through `list` before answering.
- `/api/health` is public: it gives states. Anything that says why goes in `/api/activity`.
- A screenshot is served only when a row names its key, as a JPEG with `nosniff` and an empty CSP.

**Several answers are generated rows, sent as they are**: `current` in the asset view, triage, saved searches,
notifications, active runs. A new column in those tables is a new field of the API. A `jsonb` column is a
`[]byte` in Go, which encodes as base64: pass it through `raw`, as `currentView` does for `headers`.

## Writes

- A write of more than one statement goes through `inTx`. The function returns the status and body, and they
  are sent after the commit. An error, a refusal included, rolls back.
- What must only happen after the commit goes after `inTx`, which reports it: `patchSavedSearch` asks for an
  evaluation there, or the evaluator would not see the alert.
- Read, change, write needs the row locked. `patchTriage`, `patchSavedSearch` and `patchProgram` do
  it, the last one with `FOR NO KEY UPDATE`: `FOR UPDATE` would wait for a report being ingested. `patchRule`
  does not: closing a rule already closed by another edit changes no row, which `endRule` answers with a `409`.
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
| feed (the same, as `feed`) | change time, change id | it is not a feed cursor |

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
   `cmd/recon/serve.go`.
5. Test it in the integration tests with `newClient`, including the refusal.
6. Update the [guide](../guide/api.md), and `web/src/lib/types.ts` if the interface reads it.

Never add a `DELETE` on a program, a rule or an asset
([P2](../guide/principles.md#p2-nothing-is-deleted)).

## Tests

`routes_test.go` reads the route table from the source of `server.go`. Three tests run over all of it, so a new
route is covered without being named: keep registering routes in `Handler`, with a literal pattern.

| Guarded | By |
|---|---|
| every route but the public ones refuses a request without a credential, the API key does not open a job's routes | `server_test.go` |
| no `GET` writes: each answers on a read-only database. A malformed id answers `404`, like an unknown one | `instance_integration_test.go` |
| bearer, cookie, origin, tampering, expiry, key change, signing out | `auth_test.go` |
| an unknown API path or method is a JSON `404`, a `500` keeps its reason for the log, each answer of a sync | `server_test.go` |
| run tokens, their purpose, the `409` on a second copy | `internal/runs/token_test.go`, `internal/runs/jobs_integration_test.go` |
| health, activity, settings, empty lists that are not `null` | `instance_integration_test.go` |
| programs and rules: refusals that change nothing, due dates that follow, two edits at once | `programs_integration_test.go`, `rules_integration_test.go` |
| what is queued by a recon or by the N oldest, the run pages, the certificate feed per wildcard | `runs_integration_test.go` |
| manual entry, probe and render with their reasons, screenshots and their headers, the asset page, pivots, triage | `assets_integration_test.go` |
| refused queries, facets, paging with a cursor, the four exports | `search_integration_test.go` |
| the feed, mark as seen, saved searches, an alert evaluated after its commit | `feed_integration_test.go` |

A new route that takes an id and reads its body first needs a valid body in
`TestUnknownAndMalformedIDsAnswer404`.

Not covered: the limit on a report (64 MiB), an export cut by a failure
once it has started, `capped` on the unseen count.
