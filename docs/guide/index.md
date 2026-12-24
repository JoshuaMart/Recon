---
description: What Recon does, the services around it, and how a name travels through it.
---

# Overview

Recon keeps one inventory of everything the programs you hunt on expose. It fills it when you ask for a
recon or when a certificate shows a new name, checks on its own what still answers, and lets you search it.

```mermaid
flowchart LR
  P[Programs<br/>and scope] --> D[Discovery<br/>recon, certificates, by hand]
  D --> V[Verification<br/>what still answers]
  V --> R[Rendering<br/>technologies, screenshot]
  R --> S[Search,<br/>changes, alerts]
  V --> S
```

| Brick | Answers | Page |
|---|---|---|
| Programs and scope | What am I allowed to look at? | [Programs and scope](programs.md) |
| Discovery | What exists under this wildcard? | [Discovery](discovery.md) |
| Certificate Transparency | What name was just issued a certificate? | [Certificate Transparency](certificate-transparency.md) |
| Runs | Where and when do the scans run? | [Runs and runners](runs.md) |
| Verification | What still answers, what died? | [Verification](verification.md) |
| Rendering | What does it run, what does it look like? | [Rendering](rendering.md) |
| Search | Which assets are worth a look? | [Search language](search.md) |
| Changes and notifications | What moved since last time? | [Changes and notifications](notifications.md) |
| Interface and API | Where do I see it, how do I script it? | [Interface](interface.md), [HTTP API](api.md) |

## The services around it

Recon is one program: the API, the interface and every background loop. It decides and remembers. The
scanning is done by separate services, which never reach its database. Only the reading of a page is its own: a
library, the Fingerprinter, drives the browsers and names the technologies.

```mermaid
flowchart LR
  SE[ScopesExtractor] -->|scopes, polled| R[Recon]
  CT[certstream] -->|new certificates| R
  R <-->|targets, report| FR[FastRecon]
  R <-->|page, screenshot| CH[Chrome]
  R <--> DB[(PostgreSQL)]
  R -->|Discord, webhook| N((you))
```

| Service | Does | Without it |
|---|---|---|
| ScopesExtractor | tracks the scopes of the bug bounty platforms | manual programs only |
| FastRecon | enumeration, DNS, port scan, HTTP probe | runs stay queued |
| Chrome, one or more | opens a page | no technologies, no screenshots |
| certstream | streams new certificates | no Certificate Transparency |

## What you decide, what runs alone

| You start it | It runs alone |
|---|---|
| a recon on a wildcard, or automatically on each new one if you set auto-scan | the scope sync |
| the recon of the N oldest wildcards | the certificate feed, and the probe of the names it brings |
| probe or render one asset now | verification of known hosts, once enabled |
| triage, tags, notes, saved searches | renders of services that are new or changed |

The rules behind these choices are in [Principles](principles.md).
