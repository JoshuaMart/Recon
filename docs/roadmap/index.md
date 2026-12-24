---
description: What is left to build, in order, with what each step delivers and when it is done.
---

# Roadmap

What exists is described in the [guide](../guide/index.md). This page holds only what does not.

```mermaid
flowchart LR
  F[1 Fix what is wrong] --> B[2 BBOT import] --> P[3 Finish what was designed] --> L[Later]
```

| Step | Delivers | Done when |
|---|---|---|
| **1 Fix what is wrong** | the bugs of the [TODO](todo.md#bugs), most serious first, each with a test that fails without the fix | the "Serious" list is empty |
| **2 BBOT import** | names from a BBOT scan enter the inventory | an `output.json` declares its names, classified against the program's scope, and observes nothing |
| **3 Finish what was designed** | the small pieces the design named and the code never got | each one is built, or dropped from here |

## BBOT import

You run BBOT yourself, and hand its event stream to Recon as one more way for a name to enter.

```mermaid
flowchart LR
  F[output.json] --> P[parse events]
  P -->|DNS_NAME, URL,<br/>OPEN_TCP_PORT| D[declare the names]
  P -->|TECHNOLOGY, banners,<br/>status| L[lineage only]
  D --> S[classify against<br/>the program's rules]
  S -->|in scope| Q[resolve, jittered]
  S -->|other| K[stored only]
```

| Piece | Is |
|---|---|
| `POST /api/programs/{id}/imports/bbot` | takes the file, answers per name: created, already known, out of scope, refused |
| `recon import bbot <program> <file>` | the same from the command line |
| a parser package | from the event stream to names, with no database |

| Rule | Because |
|---|---|
| An import declares, it does not observe | the scan ran elsewhere, at a date Recon did not choose. Only scanners write observations, and technologies come from the Fingerprinter ([P4](../guide/principles.md#p4-one-producer-per-value)) |
| BBOT's idea of the scope is ignored | only the program's rules decide |
| A new name is a candidate due for `resolve` | a claim earns the cheap probe |
| An archived asset is not revived | a file is not evidence that something came back |

Already in place: the source `bbot`, accepted by the database and by `source:` in the search. To decide:
whether imported names are probed with verification off, as certificate names are, or wait for it like
manual entries.

## Finish what was designed

| Piece | Today | Worth |
|---|---|---|
| Render priority | every trigger from a scan is normal; only **Render now** is high | a service found through a certificate, or entered by hand, should pass a recon's thousand services |
| Render queue estimate | the activity panel shows the queue, not its rate | how long until it drains |
| Screenshots on S3 | local disk only | backups off the VPS, for the dumps too |
| Autocompletion of technologies | the **Fields** panel lists fields, not values | the Fingerprinter serves its list at `GET /detections` |

## Later

Not decided, no order.

- Scheduled recon of the oldest wildcards, if starting them by hand turns out not to be enough
- More discovery sources: reverse WHOIS, ASN, archives
- An MCP server in front of the search API
- Screenshot differences shown in the timeline

## How a step is built

1. A structural decision goes through these pages first, then into code.
2. A step ends with something usable and with integration tests for what it added.
3. What it builds moves to the [guide](../guide/index.md) and the [agents pages](../agents/index.md), in the
   same commit, and leaves this page.
