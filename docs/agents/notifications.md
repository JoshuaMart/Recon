---
description: The outbox and its trailing windows, the evaluator's passes, the health watcher, delivery and retries.
---

# Notifications

How `internal/notify` decides, stores and sends messages. What notifies, and the settings:
[Changes and notifications](../guide/notifications.md).

```mermaid
flowchart LR
  SC[Scheduler<br/>recon ended, CT names live] --> Q
  EV[Evaluator<br/>saved searches] --> Q
  WA[Watcher<br/>components] --> Q
  Q[Enqueue, in the<br/>caller's transaction] --> N[(notification)]
  N -->|due, every 15 s| S[Sender] --> C[channels]
```

Three loops, wired in `cmd/recon/serve.go`: `Evaluator`, `Sender`, `Watcher`. They meet in the database. The
scheduler has no loop here: it calls `Enqueue` in the transaction that closes a run.

## The outbox

**`Enqueue` takes the caller's queries, bound to its transaction.** The message is written with what caused
it or not at all, so a crash neither loses nor invents one. Never call it with the pool from code that also
writes the cause.

| Kind | Group | Window |
|---|---|---|
| `recon_finished` | the run | none |
| `ct_live` | the program | `CTWindow` |
| `saved_search` | the search | `SavedSearchWindow` |
| `broken`, `recovered` | the component | none |

- A window is trailing: the first event sets the due date, the next ones are appended and never move it.
- The open notification of a group is one **never tried and due later**. One waiting for a retry is closed:
  a channel may already have it, and would miss what joins it.
- Items are capped at `MaxItems` in SQL, `total` counts everything. Give `Count` when `Items` is already cut.
- `title` is the bare name for a saved search and for `ct_live`. `Compose` writes the sentence at sending
  time, from the total. The settings page writes its own, from the same row.
- A new kind needs a migration: the table checks its values.

## The evaluator

```mermaid
flowchart TD
  K[kick: report, render, search saved] -->|settles 10 s| P
  T[timer, 15 min] --> P[pass over the alerting searches]
  P --> M[search.Matches] --> A[insert new match rows,<br/>delete the ones gone]
  A --> F{evaluated before?}
  F -->|no| R[record only]
  F -->|yes, rows added| E[Enqueue]
```

- **Each search is one transaction**: matches, message and `evaluated_at` commit together. One that fails is
  logged and does not stop the others. The search is read again under its lock, since it may have been
  edited after the list was read.
- **The first pass is silent.** `evaluated_at` is NULL until it has run. `UpdateSavedSearch` sets it back to
  NULL when the alert is turned on, or when an alerting search changes its query or view. Any other way of
  changing what a search selects must do the same, or its whole inventory notifies.
- Turning an alert off deletes its match rows.
- `Kick` never blocks and carries nothing: it means "soon". Kicks arriving while one waits are merged. The
  API kicks before its transaction commits, which the settling delay covers.
- Only reports, renders and saved search edits kick. A scope sync, a declared asset, a certificate name or a
  triage edit waits for the next pass.
- A pass runs every alerting search over the whole inventory, not over what changed. While renders flow,
  that is about once per settling delay.
- A search over `search.MaxMatches` is left as it was. See [Search](search.md#matches).

## The watcher

`Watcher` runs its checks each minute, and keeps `failing_since` and `announced` per component in
`health_state`: a restart neither repeats an announcement nor forgets a failure.

| Transition | Writes |
|---|---|
| first failure | `failing_since` |
| failing for `BrokenAfter`, not announced | a `broken` message, `announced` |
| works again, announced | a `recovered` message, then a clean row |
| works again, not announced | a clean row, no message |

`serve.go` builds the list from the configuration, so an unconfigured component is never checked. The
Fingerprinter's check reads the dispatcher's own state, not the service. The scope sync's reads the last
error against the last success, a refused suspicious pass included, and fails when that state cannot be read:
a fault must not announce a recovery. Each pass deletes the rows of components
no check names, so one that left the configuration does not stay a problem.

A new check is a `Check`: a stable component name, since it is the key of its row, and a probe that bounds
its own time. Checks run one after the other.

## Delivery

- The sender claims due notifications one at a time, 20 per tick at most, and sends each channel by channel.
  **The claim counts the attempt before the message leaves** (`ClaimNotification`): that closes it to the events
  of its group while it is on its way, and a crash in between only costs an attempt.
- `delivered` lists the channels that have the message: a retry goes to the others.
- **At least once.** The channel is recorded after its answer, so a crash between the two sends it again.
- After each failure the wait comes from `backoff`. Past its end, the outcome is `failed` and the row stays,
  with its last error.
- With no channel, the outcome is `no_channel` and the row stays. Nothing purges the table.
- A `429` is a failure like any other: `Retry-After` is not read.
- A redirect that turns the `POST` into a `GET` is a failure: the message would be lost behind a `200`.
- What a channel answers is stored, so it goes through `storable`: PostgreSQL refuses a NUL or a cut letter, and
  an attempt that cannot be recorded is made again at each pass, before every other message.

**Two secrets are guarded.** A webhook URL holds its token, and `net/http` puts the URL in its errors:
`stripURL` removes it, since the error is stored and served by the API. The three settings are tagged
`secret`, which keeps them out of the settings route and of the logged configuration.

**The text is hostile.** Titles come from the targets. `Discord` puts them in a code block, replaces the
fences inside, and disables mentions. The link stays out of the block, as it is Recon's own. One that leaves no room for the
text is left out: Discord takes 2000 characters, and a saved search's link holds its whole query. A new channel
needs the same care with its own markup.

## Tests

| Guarded | By |
|---|---|
| joining and leaving a window, the cap, a message on its way or being retried left closed | `outbox_integration_test.go` |
| entering, leaving and coming back, the silent first pass, an alert turned off and on, renamed, or edited during a pass, a search that fails or is past the cap, the settling delay | `evaluate_integration_test.go` |
| the backoff and giving up, a burst, retries per channel, no channel, the token kept out of errors, an answer PostgreSQL cannot store | `sender_integration_test.go` |
| one announcement and one recovery across restarts, a component no longer checked, the sync check | `health_integration_test.go` |
| Discord's block, mentions and length, the webhook's body and header, redirects | `channels_test.go` |
| the HTTP and disk checks | `checks_test.go` |
| titles, text, labels, links | `notify_test.go` |
| the message of a recon that ends, fails or is interrupted, and of a certificate name going live | `internal/runs` |

No test: the timers of the three loops.
