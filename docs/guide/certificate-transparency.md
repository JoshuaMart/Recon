---
description: New certificates are watched live, and a name under one of your wildcards is probed as soon as it appears.
---

# Certificate Transparency

Every public certificate is written to public logs. A staging host usually gets its certificate before it gets
traffic, so watching the logs shows its name while it is still fresh.

```mermaid
flowchart LR
  L[Certificate logs] --> C[certstream] -->|live| M{under one of<br/>your wildcards?}
  M -->|no| X[ignored]
  M -->|yes| N[candidate] --> D[DNS probe]
  D -->|resolves| F[full probe<br/>within 5 minutes]
  D -->|does not| R[tried again,<br/>less and less often]
  F -->|a service answers HTTP| T[notification]
```

The feed is on in the stack. Setting `CT_URL` to an empty value in `.env` turns it off.

## What a certificate brings

| The certificate names | Recon |
|---|---|
| a new name under a wildcard | creates a candidate and probes it |
| a name you excluded | stores it out of scope, never probes it |
| a name already in the inventory | does nothing, whatever its state |
| an archived name | brings it back as a candidate: a new certificate is the strongest sign it is returning |
| `*.example.com` | counts it. It names no host |

A name under the wildcards of two programs enters both. `example.com.evil.net` matches neither: names are
compared label by label, not by their ending.

## Probed ahead of everything else

A fresh name is worth minutes, so it has its own lane:

- **It is probed even with verification off.** Only the names certificates brought are, never the rest of the
  inventory.
- **It goes ahead of the queue.** It still waits for the scan in progress: FastRecon takes one run at a time,
  so with the default runner a long recon delays it. The [Scaleway runner](runs.md#where-a-run-executes) moves
  recons elsewhere and keeps the local FastRecon free.
- **It leaves the lane once a full probe has reached it**, or once it is archived. From then on
  [verification](verification.md) keeps it fresh, if it is on.

A name that does not resolve is tried after 1, 5 and 15 minutes, then 1, 6 and 24 hours, then every 3 days.
A new name that never resolved is archived after about two weeks.

You are notified when a service answers HTTP: one message per program, five minutes after the first one, so a
certificate with many names makes one message ([Changes and notifications](notifications.md)).

## Keeping the noise out

**The hourly ceiling.** Each program has `ct.max_per_hour` places (40) per clock hour, so a wildcard on shared
infrastructure cannot flood the inventory. A name already known takes no place; one
you excluded does, since it is stored. Past the ceiling a name is not kept for later: it is counted as held back, and comes in
only if another certificate shows it.

**The switch on each wildcard.** On the **Wildcards** screen, the box in the CT column takes one wildcard off
the feed. Use it for a domain that issues a certificate per customer: it stays in scope, in recon and in
verification.

A changed switch or a new wildcard is followed within a few minutes (`ct.reload`, 5 minutes). A pause or an
exclusion holds at once.

## Can the feed see into this wildcard?

It depends on how the target issues its certificates. The CT column says what the feed brought since the
wildcard is watched:

| Shows | Means |
|---|---|
| `12 names, last 2h ago` | hosts get their own certificates: the feed works here |
| `wildcards only` | only `*.example.com` certificates: the feed names no host, recon does |
| `nothing yet` | no certificate since it is watched |
| `held back` | names refused by the hourly ceiling |
| `not watched` | the feed has not picked this wildcard up yet, or is off |
| `off` | you turned the feed off for it |

The counts start again from zero when a wildcard leaves the feed and comes back.

## What it does not do

- **It does not catch up.** What was issued while the feed was disconnected is not read later. Recon
  reconnects alone, records each connected period, and warns you after `notify.broken_after` (5 minutes)
  without a connection. A [recon](discovery.md#wildcard-recon) covers the gap.
- **It does not look at past certificates.** Only new ones pass on the feed.

## Settings

| Setting | Default | Is |
|---|---|---|
| `ct.url` | empty: off. The stack sets its own certstream | the websocket to read |
| `ct.max_per_hour` | 40 | places per program and clock hour |
| `ct.reload` | 5m | how often the watched wildcards are read again |

Under the hood: [Certificate Transparency](../agents/ct.md)
