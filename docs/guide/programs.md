---
description: Where programs come from, how scope rules decide what may be probed, and what a wildcard is.
---

# Programs and scope

A program is a set of rules that say what you may look at. Only what they put in scope is ever probed or
rendered.

## Two kinds of program

| | Synced | Manual |
|---|---|---|
| Created by | the ScopesExtractor sync | you |
| Example | a HackerOne program | MSRC, a private contract |
| Scope | the platform's rules, plus your local ones | your rules |
| Name | the platform's | yours, editable |

## The sync

Recon reads the full list of scopes from ScopesExtractor at startup, then every `scopes_extractor.interval`
(1h), or when you press **Sync now**. A pass applies the whole answer or nothing.

| On the platform | In Recon |
|---|---|
| a new program | created |
| a program gone | archived, its rules left as they were |
| that program back | active again, unless you had archived it yourself |
| a new scope | a rule is opened |
| a scope gone | its rule is closed, and kept as history |

**A pass that would archive too much is refused.** An empty answer, or one that drops more than
`scopes_extractor.max_removed_ratio` (0.5) of the active synced programs, looks like a fault rather than
half the programs closing at once. Nothing changes, and the scope sync is reported as broken. If the change is
real, archive those programs by hand: only active ones count.

## Rules

A rule includes or excludes, with one of four matchers:

| Matcher | Covers | Platform values that become one |
|---|---|---|
| apex | the domain **and** everything under it | `*.example.com` |
| fqdn | one host | `api.example.com`, `https://api.example.com/` |
| URL prefix | a path and what is below it, on one port | `https://example.com/app`, `example.com:8443` |
| CIDR | addresses | `10.0.0.0/24`, `10.0.0.1` |

What cannot be a rule is listed on the program as **untracked**, with the reason: mobile apps, executables,
source code, a value such as `*.example.*`. The platform's type decides first, so a `mobile` store link never
puts the store in scope.

Synced rules cannot be edited, since the next pass would put them back. To narrow a synced program, add a
local exclusion: the sync never touches local rules.

## What is in scope

```mermaid
flowchart LR
  A[asset] --> X{matches an<br/>exclude rule?}
  X -->|yes| O[out of scope]
  X -->|no| I{matches an<br/>include rule?}
  I -->|yes| IN[in scope]
  I -->|no| U[unknown]
```

All three are stored, and only what is in scope is probed.

| Status | Typical case |
|---|---|
| in scope | a host under a wildcard |
| out of scope | an excluded host |
| unknown | the address a host resolves to, a host whose rule was closed, a name you added outside the rules |

- A service follows its host, a URL its service.
- An included URL puts its host in scope, so the host is scanned on every configured port. Of its services,
  only the one on that port is in scope.
- An excluded URL takes out that path and nothing else. The service keeps being probed.
- A CIDR rule classifies addresses only. It neither starts a scan of the network nor changes the status of
  a host that resolves into it.

A rule change applies at once to the whole program. Every asset that moves is recorded as a change.

## Wildcards and auto-scan

Each included apex is a wildcard, with its own recon history. A recon never runs on a timer: you start it, or
auto-scan queues one when a wildcard appears.

| `discovery.auto_scan` | When a wildcard appears |
|---|---|
| `off` (default) | nothing, it shows as never scanned |
| `on_new` | one recon is queued |

Each program can override it. A wildcard that appears while its program is paused or archived is not queued
later. A rule that is closed, then opened again, starts a new wildcard with no history; editing the note
of a rule changes nothing else.

## Program states

| State | Set by | Effect |
|---|---|---|
| active | default | probed, rendered, watched for certificates |
| paused | you | none of that. No asset dies from it: Recon stopped looking, nothing more |
| archived | you, or the sync | the same as paused |

The sync only archives active programs: one you paused stays paused when it leaves the platform. Nothing is
ever deleted ([P2](principles.md#p2-nothing-is-deleted)).

## Adding hosts and URLs by hand

On a program's page, paste host names, addresses or URLs, up to 1,000 at a time. Each one answers for itself:
new, already known or refused, with its scope status.

- An in-scope host is due for a full scan at once, which needs [verification](verification.md) to be enabled.
- A URL also declares its host and its service. It is rendered as written once that service answers, which
  needs its port to be in `discovery.ports`.
- An address is stored but never probed, since scans start from names.
- What the rules do not cover is stored as unknown and never probed.

Under the hood: [Scope](../agents/scope.md)
