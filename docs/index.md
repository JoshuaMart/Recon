---
layout: home
title: Recon
titleTemplate: Attack surface management
description: Personal attack surface management for bug bounty, built around a searchable inventory.
hero:
  name: Recon
  text: Attack surface management
  tagline: For bug bounty. Find assets the others miss, find them first, and query them precisely.
  image:
    src: /logo.svg
    alt: Recon
  actions:
    - text: Read the design
      link: /architecture/principles
    - text: Search language
      link: /architecture/search
      theme: alt
features:
  - title: Coverage
    details: "Find what others miss: recon on a wildcard when you ask for it, BBOT imports, manual entries."
  - title: Freshness
    details: "Find it first: Certificate Transparency, then an immediate probe of the new name."
  - title: Exploitability
    details: "Find what is worth a look: a filter language over technologies, version ranges, status codes, ports and headers."
---

## The services around Recon

Recon owns the inventory. Scope tracking and scanning live in their own repositories.

| Service | Role |
|---|---|
| [ScopesExtractor](https://github.com/JoshuaMart/ScopesExtractor) | Syncs program scopes from YesWeHack, HackerOne, Intigriti and Bugcrowd |
| [FastRecon](https://github.com/JoshuaMart/FastRecon) | Enumeration, DNS resolution, port scan, HTTP probe. One run, one JSON report |
| Fingerprinter | Browser rendering: technologies, favicon, scripts, cookies, headers, screenshot |
| `certstream-server-go` | The Certificate Transparency feed |

## In and out

| In | Out |
|---|---|
| One user, one instance | Multi-tenancy, roles, invitations |
| Scope synced from ScopesExtractor, plus manual programs | Scraping bug bounty platforms ourselves |
| Discovery on demand, or automatically when a wildcard appears | Periodic discovery runs |
| Periodic verification of what is already known | Vulnerability scanning |
| Technologies from the Fingerprinter only | Technology detection from any other source |
| A few notifications that matter, everything else in the UI | An alert for every change, takeover detection |

## Start here

| Page | What it settles |
|---|---|
| [Principles](architecture/principles.md) | Absence of proof is not proof of absence. Nothing is deleted. |
| [Overview](architecture/overview.md) | The components and how they talk. |
| [Programs and scope](architecture/programs.md) | ScopesExtractor sync, manual programs, wildcards. |
| [Roadmap](architecture/roadmap.md) | The build order, and what is done. |
