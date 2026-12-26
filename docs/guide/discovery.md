---
description: Every way a name enters the inventory, what a wildcard recon does, and the port list.
---

# Discovery

Discovery answers one question: what exists? It only adds names and brings back what answers. Deciding that
something is gone belongs to [verification](verification.md).

```mermaid
flowchart LR
  W[Wildcard recon] --> A[asset]
  CT[Certificate] --> A
  R[Scope rule naming<br/>a host or a URL] --> A
  N[Name read in another<br/>asset's certificate or page] --> A
  M[Manual entry] --> A
  A --> S{in scope?}
  S -->|yes| P[probed]
  S -->|no| K[stored only]
```

| Entry | Starts | The name arrives as | First probe |
|---|---|---|---|
| Wildcard recon | when you ask, or on a new wildcard | measured by the recon itself | already done |
| [Certificate](certificate-transparency.md) | alone, all the time | a candidate | DNS, at once |
| Scope rule | when the rule is added | a candidate | DNS, within 15 minutes |
| Mention in a certificate or a page | alone, every 15 minutes | a candidate | DNS, within 15 minutes |
| Manual entry | when you type it | a candidate | everything, at once |

A **candidate** is a name nothing has confirmed yet. Only a scanner confirms one: a certificate proves that a
name was issued, not that it answers.

The first probe of a scope rule, a mention or a manual entry is made by verification. With
`verification.enabled` off, those names wait. Names from certificates do not.

## Wildcard recon

A recon runs FastRecon on one wildcard, through every stage:

```mermaid
flowchart LR
  E[enumerate] --> X[exclude] --> R[resolve] --> P[scan ports] --> H[probe HTTP]
```

**It never runs on a timer.** It starts when:

- you scan one wildcard, or the N oldest, from the **Wildcards** screen;
- a new wildcard appears and auto-scan is `on_new`. The default is `discovery.auto_scan` (`off`), and each
  program can override it.

Your exclusions that name a host or a wildcard are sent with the run, so FastRecon never touches those hosts.
Exclusions on a URL path or a network are applied when the report comes back.

### What comes back

| FastRecon says | The host becomes |
|---|---|
| it resolves | active, with its ports and services |
| the name exists without an address | active: a mail-only name is not dead |
| it does not exist | nothing: it is counted in the run, as `nonexistent`. A host you already have is measured, and keeps its state |
| only the zone's wildcard answers | a candidate: nothing proves the name exists |
| it was not reached | a candidate, with nothing recorded |

- **A name that does not exist is not kept.** Sources remember old certificates, by the hundred thousand on a large
  perimeter, and each name kept would be probed for two weeks. One that comes back is found by the next recon, or by
  its new certificate.
- **A name missing from a report means nothing.** A source may have failed that day
  ([P1](principles.md#p1-absence-of-proof-is-not-proof-of-absence)). A recon never moves a known asset toward
  death.
- **An archived host that resolves again** comes back as active.
- **Each source is listed with its status** on the run's page, so a source that failed is not read as an empty
  perimeter.
- **The date of the last recon moves only on success.** A failed one leaves the wildcard among the oldest.

A message says when a recon ends, with its counts or its error. Where it runs, and what happens when it fails,
is in [Runs and runners](runs.md).

### Source keys

Some enumeration sources need an API key. The keys belong to FastRecon: `.env` for the one in the stack, the
job definition for Scaleway. Recon neither stores nor sees them. A source without its key is reported as
`skipped_no_key`.

## Mentions

An asset names others. The certificate of `mail.example.com` is often valid for `smtp.example.com` too, and a page
loads its scripts from `cdn.example.com`. Every 15 minutes, Recon reads those names in what it already holds, and
adds the ones it does not know. Finding them sends nothing to anyone.

| Read in | Holds |
|---|---|
| the certificate of a service | the names it is valid for, `*.` ones left out |
| a rendered page | the hosts it loaded something from |
| the redirects of a page | the hosts the browser went through |

- **Only a host under one of your wildcards and in scope is added.** An exclusion holds, and the others are not even
  stored: any page names dozens of third parties.
- **The host goes to the program of the wildcard**, even when the page belongs to another program.
- **A name proves nothing.** It is a candidate until a probe answers, and leaves like any candidate that never does.
- An archived host is not brought back by its name.

`source:mentioned` finds them, and the asset's page says which asset named each one.

## The port list

`discovery.ports` is sent with every run, so recon and verification look at the same ports. A port earns its
place if it can carry a finding.

| Family | Ports by default |
|---|---|
| Web | 80, 443, 8080, 8443, 8000, 8090, 9000, 9443, 3000, 5000 |
| Admin and orchestration | 2375, 2376, 6443, 10250, 15672, 5601, 8983, 9990, 2083, 2087 |
| Databases and stores | 3306, 5432, 27017, 6379, 9200, 11211, 9042, 2379 |
| Remote access and proxies | 3389, 5900, 1080, 3128 |

### Ports tried first

A host that drops everything costs 9 seconds a port, and most hosts of a large perimeter do. So a scan starts with a
few ports, and asks for the others only where one answers.

```mermaid
flowchart LR
  F[80, 443, 8080, 8443<br/>+ known ports] -->|open or refused| A[the rest of the list]
  F -->|silent| S[nothing more:<br/>the host keeps its state]
```

- `discovery.first_ports` holds the four. `[]` scans the whole list everywhere.
- **The known ports are those of the hosts being verified**, so a service on 9443 alone is still measured. A recon
  starts with the four only.
- **What it misses**: a new host that listens on another port alone, and drops the rest.

### Hosts open everywhere

Some firewalls and proxies accept a connection on every port, whether or not a service is behind it.

| Open ports on the host | What becomes a service |
|---|---|
| 12 or fewer | each open port |
| more than 12 | only those that answer over HTTP |

A site behind such a front is therefore kept, without a list of databases that are not there. The limit is fixed in the
code.

## Manual entry

A program's page takes up to 1000 hosts and URLs at once, and answers for each one: created, already known,
its scope, or why it was refused.

- **A host** is due for a full probe at once: you typed it to see what it exposes.
- **A URL** also declares its host and its service. The page is [rendered](rendering.md) as you wrote it once
  the service has answered.
- **Typing it does not put it in scope.** A name no rule covers is stored and never probed. Add a rule for it
  ([Programs and scope](programs.md)).
- **An IP address** is stored and never probed: only named hosts are scanned.

## What it refuses to do

- Scan a wildcard whose rule is closed, or whose program is paused or archived.
- Run two recons at once on the same wildcard.
- Keep what FastRecon reports outside the wildcard it was given.

Under the hood: [Runs](../agents/runs.md), [Ingestion](../agents/ingestion.md)
