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
    - text: Read the guide
      link: /guide/
    - text: For coding agents
      link: /agents/
      theme: alt
    - text: Roadmap
      link: /roadmap/
      theme: alt
features:
  - title: Coverage
    details: "Find what others miss: recon on a wildcard when you ask for it, certificates, manual entries."
  - title: Freshness
    details: "Find it first: Certificate Transparency, then an immediate probe of the new name."
  - title: Exploitability
    details: "Find what is worth a look: a filter language over technologies, version ranges, status codes, ports and headers."
---

## In and out

| In | Out |
|---|---|
| One user, one instance | Multi-tenancy, roles, invitations |
| Scope synced from ScopesExtractor, plus manual programs | Scraping bug bounty platforms ourselves |
| Discovery on demand, or automatically when a wildcard appears | Periodic discovery runs |
| Periodic verification of what is already known | Vulnerability scanning |
| Technologies from the Fingerprinter only | Technology detection from any other source |
| A few notifications that matter, everything else in the UI | An alert for every change, takeover detection |

## Three sections

| Section | For | Answers |
|---|---|---|
| [Guide](guide/index.md) | you | what each brick does, why, and what you can set |
| [For coding agents](agents/index.md) | whoever changes the code | what the code does not say at a glance |
| [Roadmap](roadmap/index.md) | both | what is left to do, open TODOs, known limitations |
