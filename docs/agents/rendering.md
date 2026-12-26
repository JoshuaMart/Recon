---
description: The render dispatcher, how it drives the Fingerprinter library, how a result is written, normalized and compared, and how screenshots are stored.
---

# Rendering

From a due date to a fingerprint observation, technologies and a screenshot. When a render happens and what
can be set: [Rendering](../guide/rendering.md).

```mermaid
flowchart LR
  DB[(due renders)] --> P[Pass<br/>every 2 s]
  P -->|claim| G[goroutine]
  G -->|Client.Scan| FP[Fingerprinter<br/>library]
  FP <-->|CDP| CH[Chromes]
  FP -->|result| W[Writer.Result]
  FP -->|target silent| U[Writer.Unreachable]
  FP -->|browser lost| X[pause,<br/>nothing written]
  W & U --> DB
```

`internal/fingerprint` is the only package that drives the library (`client.go`, `probes.go`), and the pure part
(normalization, versions, images). The others use its result types, `model`.
`internal/render` holds the `Dispatcher` (`dispatcher.go`, how a render ended in `outcome.go`, the health
and the version in `health.go`) and the `Writer` (`writer.go`, then `technologies.go`, `screenshots.go` and `current.go`).

## The due date is the queue

- A trigger never adds a row: it pulls `next_render_at` in and raises `render_priority`
  (`TriggerRender`, `TriggerChildURLs`). Ingestion always triggers at normal. Only the API uses high.
- After the trigger, only a written outcome moves the date. A refused, failed or interrupted render stays
  due, so a restart needs no recovery.
- `DueRenders` checks scope, program state and archiving itself. `RerenderAll` (new major version) relies on
  it: it sets dates without looking at any of them.
- `ingest` writes the HTTP state **before** it triggers: the trigger refuses a service without one.

## Dispatching

`Pass` claims as many renders as there are free slots, paging down the queue (10 pages of 200) past what
politeness holds back. In-flight ids and the counts per host and per registrable domain are in memory: one
process is assumed.

`released` holds the assets whose render ended since the pass read the queue. The page in hand may still call
them due, and without it they would be rendered twice.

| `Client.Scan` returns | Class | Effect |
|---|---|---|
| a navigation that failed or timed out, no response | `UnreachableError`, with a reason | written as an `error` outcome |
| anything else | plain error | 30 s pause, nothing written. The third in a row on one asset (`maxFaults`) puts that asset off instead (`Postpone`). Any answer about the target ends the row |

- **The split between target and renderer rests on the text of the library's errors** (`navError`), which has no
  type for them. It is read from its start: a browser lost midway quotes the navigation it was in. If the
  library rewords them, a dead target pauses the whole dispatcher instead of backing off:
  `TestARenderInARealBrowser` says so.
- **Nothing is refused for lack of room.** The library runs a third of its page limit at once and makes the
  others wait. `Client` sets that limit to three times `render.concurrency`, so none waits.
- A pause returns from `Pass` before the health check, so browsers that are down are asked every 30 s.
  While they answer, it is once a minute. `Health` asks every browser: renders are spread over all of them.
- `Client` connects on the first `Health` that finds them up, and the library reconnects by itself after that.
  `New` fails without them, and Recon must start.
- The version is the one of the module in the build, so it only moves with `go.mod`. A major version change needs
  two semantic versions: anything else justifies nothing (`Major`), `dev` in a test included.

## Writing a result

`Writer.Shot` prepares the image, then `Writer.Result` does everything else in one transaction:

1. `Observe` the normalized data, deduplicated as any other layer.
2. Replace the technologies, one change per difference. The first success (`last_render_at` empty) records
   none.
3. `render_changed` when anything but the technologies differs from the last **successful** observation: a failed
   render is an observation of the same layer, and says nothing of the page.
4. Project on `asset_current` for search: header values come from the last hop, header names from all, and the status and
   title from the last answer **of this host and port** (`fromService`). Chrome's own redirect to HTTPS is skipped: it
   carries `non-authoritative-reason`, and the target never sent it.
5. `Settle` the `fingerprint` layer: see [Lifecycle](lifecycle.md).
6. Schedule: periodic, or the retry curve when there is no usable screenshot and the page is not a redirect.
7. Store the files, then their row.

The writes use a context that shutdown does not cancel: a result already paid for is kept.

`render_failures` counts target failures and missing captures in a row. The delay is `render.retry` doubled
each time, capped at `render.periodic` (`retryAfter`). A trigger pulls the date in without resetting it.

## Normalization

`Normalize` decides what is compared, so what it lets through is what writes changes. A new volatile field
that is not handled writes one observation and one change per render and per asset.

| Treatment | For |
|---|---|
| dropped | cookie values, sizes, addresses, scan date, and headers that measure the request (`droppedHeaders`) |
| name kept, value emptied | request ids, timings, cache and edge headers (`volatileMarkers`, `cacheHeaders`): the name is evidence, the value is noise |
| rewritten | CSP nonces, and URLs through `canon.URL`, which removes the query and the fragment |
| dropped as random | cookie names of 16 characters or more that mix digits and letters without a separator (`randomName`) |
| sorted | everything but the redirect chain, whose order is the information |

`volatileMarkers` match anywhere in a header name. The proof of a detection is stored with the technology and
not compared: two renders can cite different evidence. The library's version is stored apart, so an
upgrade alone writes nothing.

## Versions

`ParseVersion` reads the leading dotted number, up to 6 parts, into an integer array that PostgreSQL compares
element by element. `1.24` stays `{1,24}`: padding would invent precision. No leading number gives `NULL`,
which only the unknown version filter matches. `Precision` is true when one version is a strict prefix of
the other.

## Screenshots

- The hash is 64 bits: the image reduced to 8×8 grey, one bit per pixel above the mean. A distance of
  `SameImage` (6) or less is the same page.
- The comparison is with the **last** kept image only. A page that alternates between two looks stores each
  switch.
- Keys are the SHA-256 of the re-encoded file, so services showing the same default page share one file.
- Therefore **a render never deletes a file**, only rows beyond `screenshots.keep`. `CollectGarbage`, hourly
  in the dispatcher's loop, deletes files that no row names and older than an hour.
- **Two renders can write one key at once**, so `Dir.Put` gives each its own temporary file.
- That hour protects a file written before its transaction commits. A `Storage` must refresh the write time
  when it stores an existing key, as `Dir.Put` does.
- `Dir` is the only `Storage`. The API serves a key only when a row names it, and serves none without
  `render.browsers`, since `serve.go` sets the storage with the dispatcher.

## Pitfalls

- **Faults are counted per asset, in memory.** Without it, a page the renderer always fails on stays first in
  line and pauses every other render at each try.
- **A result that cannot be written** is logged and stays due, without a pause: the target is rendered again
  on a following pass, 2 seconds later at best.
- **PostgreSQL takes neither a NUL nor broken UTF-8**, and a page can put both in its title: `storable` passes the
  whole result through JSON, which mends it. Without it the result is one that cannot be written, and the target is
  rendered without end. It also drops the page's body, which nothing here reads.
- **The probes outside the browser leave from Recon**, which reaches PostgreSQL, while a target chooses where its
  names point. `probeClient` checks each address once resolved, and refuses those of this machine and of the
  networks it is on. A client given to the library replaces its own, so its rules (same host only, the
  `User-Agent`) are written there again.
- **A panic in the library is a panic in Recon.** `Client.Scan` recovers its own goroutine, not the ones the
  detections run in.
- **`inactive` services are still rendered**, on the retry curve.
- **A failed render leaves `browser_status` as it was**, like every render column: it says what the last successful render got.
- **Migration `00020` holds a copy of `fromService`** in SQL, for the renders older than it. It runs once: a later change
  of the rule needs its own.
- **Politeness is by name.** Many domains on one address are not held back.

## Tests

| Guarded | By |
|---|---|
| target or renderer, what a page wrote that PostgreSQL refuses, a browser down | `internal/fingerprint/client_test.go` |
| a render, its failures and a browser that restarts, on a real Chrome | `internal/fingerprint/client_integration_test.go` |
| the networks the probes stay off, their redirects | `internal/fingerprint/probes_test.go` |
| volatile fields, order, versions, precision, major | `internal/fingerprint/normalize_test.go` |
| same image, key traversal, listing, one key written twice, at once or later | `internal/fingerprint/screenshot_test.go` |
| URL, politeness, retry curve; what search reads of a render | `internal/render/dispatcher_test.go`, `current_test.go` |
| what may be rendered, the queue's order and paging, a renderer that is down, shutdown | `internal/render/dispatcher_integration_test.go` |
| a page the renderer fails on, a result that cannot be written, the renderer's version | `internal/render/faults_integration_test.go` |
| dedup, technology changes, a failure between two renders, backoff, missing capture, redirects | `internal/render/writer_integration_test.go` |
| the cap on screenshots, garbage collection, files two services share | `internal/render/screenshots_integration_test.go` |
| what gives a render its date: a recon, an answer that moved, a program paused and back | `internal/runs/render_integration_test.go` |

`pass` in the fixture of `internal/render` waits for the renders it started, so its tests never sleep.

No test: the hourly timer of the garbage collection.
