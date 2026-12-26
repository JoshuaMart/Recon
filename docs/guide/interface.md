---
description: The screens of the console, what each one is for, and how triage works.
---

# Interface

Sign in at the public URL with the API key. The eye reveals it until you hide it or submit.
Sessions last 30 days. Changing the key ends all sessions.

On small screens, open the main menu beside the logo: the number on it counts the unseen changes. In Settings,
tap the current section to switch or to sign out. Escape closes either menu.

```mermaid
flowchart LR
  S[Search] --> A[Asset]
  C[Changes] --> A
  P[Programs] --> PR[Program]
  PR --> S
  W[Wildcards] --> R[Run]
  W --> S
  R --> C
  A -->|pivots, tags| S
```

## Screens

| Screen | Question it answers | What you do there |
|---|---|---|
| **Search** | Which assets are worth a look? | write a [query](search.md) or pick filters, save it, export it |
| **Asset** | What do I know about this one, and why is it here? | triage, note, probe now, render now, follow a pivot |
| **Changes** | What moved since I last looked? | filter with the same language, mark as seen |
| **Programs** | What am I hunting on? | create a manual program, sync now, open one or its assets |
| **Program** | What is in scope here? | add or close a local rule, pause or archive, set auto-scan, add hosts and URLs |
| **Wildcards** | What have I not scanned in a while? | scan one, scan the N oldest, turn the certificate feed off for one |
| **Runs** | What did the last scans bring? | read the last 100 runs by kind and state, their errors, open what one found or changed |
| **Settings** | What is in effect, and is everything up? | rename, delete or alert on a saved search, read the last notifications, sign out |

## Settings

| Section | What you find there |
|---|---|
| Overview | Service status, queue size, screenshot storage and the running version |
| Saved searches | Rename or delete a search, or switch its alerts on or off |
| Notifications | Recent messages and their delivery status |
| Configuration | Read-only values grouped by topic, open on a wide screen and folded on a small one. What was set and its default, and the names Recon ignored |

Bookmark a section to return to it directly after signing in. If saved searches fail to load, choose
**Retry**, as for the configuration. Notifications refresh every 30 seconds and keep the last list visible if a
refresh fails.

In Configuration:

- **Find a setting** looks in the names, the explanations and the values. **Changed** keeps what differs from the
  defaults.
- **Variables** and **File keys** switch between the two ways to write a name. A setting marked "in the file only"
  has no variable.
- A duration or a share is followed by what to write for it: 21 days is `504h`.
- A name that is no setting is listed at the top, most often a misspelled one.

## Search

- Services are listed by default. The **hosts** view groups them by name or address.
- On a wide screen the list is a table: status, technologies, network, program and age each keep their column.
- The status and title are [the browser's](rendering.md#the-status-shown), and the **Status** filter reads the same ones.
- The **screenshot grid** is the fastest way to scan a large result by eye.
- `/` puts the cursor in the query. The [filters](search.md#facets) under it pick or exclude values, and each one in
  use says what it holds. **Clear all** empties the query.
- **Saved searches** opens a saved one, or saves the current one under a name.
- The whole search is in the address, so it can be bookmarked.
- Export gives URLs, hosts, CSV or JSON lines, up to 100,000 rows. CSV and JSON list the matching assets one
  by one, in the hosts view too. The URLs leave out the [HTTP duplicates](search.md#without-the-http-duplicates), unless told otherwise.

## Changes

The feed groups by day, then by asset: what happened in a row to one asset is one block. Each change shows **what
moved and nothing else**: the old value and the new one, or what left a list (`-`) and what entered it (`+`).

- **Unseen** is the default view. **All** adds the changes already seen.
- The box takes the [search language](search.md), plus the kind of a change. The filters pick or exclude kinds and
  programs.
- A block stops at six changes. Open the asset for the rest.

## Lists

Programs, Wildcards and Runs share the same habits:

- The filters are in the address: going back to a list finds it as you left it.
- Each filter says how many rows it would show.
- In Programs and Wildcards, a click on a column name sorts by it, a second one reverses it. Runs are newest first.
- A number of assets, wildcards or changes opens them.

**Scan the oldest**, in Wildcards, asks how many first. It takes the oldest recons among the rows the filters leave,
whatever the table is sorted by.

## Asset

The top says what it is: the status and title of the page, its state, its program. Under it, your triage.

| Block | Shows |
|---|---|
| Screenshot | the latest, and the earlier ones that look different |
| Current state | the HTTP answer, the addresses and who owns them. The answer to the browser and the one to the probe when they differ |
| Under this asset | the services of a host, with their status and title |
| Technologies | name, version, category and the first piece of evidence. A click on it opens the rest and the CPE |
| Response headers | folded: the name and value of each, on the page the browser ended on |
| Timeline | what moved in every change, newest first. **Show everything** gives a long one whole |
| Pivots | favicon, scripts and cookies shared with a few other assets, and with how many. The ones that link nothing are folded |
| In the page | the hosts and web sockets it opens, its cookies |
| Checks | the last and next probe and render, and the failures in a row |
| Why it is here | how it was found, step by step |

What has no page, like a host or an SSH port, has no **Render now**, no technologies and no screenshot.

**Render now** passes every other render. **Probe now** puts the host first in line for the next
[verification](verification.md) run, so it does nothing while verification is off. When nothing is queued,
the screen says why.

## Triage

Your own state on an asset, whatever its lifecycle:

| State | Means | Effect |
|---|---|---|
| New | never opened | marked in the results |
| Seen | opened, or marked from the changes feed | none |
| Interesting | worth coming back to | marked in the results |
| Ignored | not worth your time | its changes leave the unseen feed |

Opening an asset marks its changes as seen, and turns New into Seen. Interesting and Ignored stay as you
set them. Tags and a note are free text.

An ignored asset still shows in search and in saved searches. Add `-triage:ignored` to leave it out, or use
`triage:interesting tag:idor` to come back to what you kept.

**Mark as seen**, on the changes screen, covers everything the current filter matches, including the rows
not loaded yet.

## Status

The navigation shows whether the database, the sync and the browsers work, and how many renders are due. A click
opens what is happening now, refreshed every five seconds:

- the runs in flight and the next ones, with the runner that has them
- the renders in flight and due, per priority
- the certificate feed, and what it brought since it connected
- the last scope sync
- every failing component, since when and why. A FastRecon that stopped answering shows only here

## What it does not do

- It does not edit the configuration: Settings shows the values in effect and how to change them, and only
  whether a secret is set. See [Configuration and operations](operations.md).
- It deletes nothing but saved searches ([P2](principles.md#p2-nothing-is-deleted)). Rules are closed,
  programs archived.
- It does not touch synced rules: a local exclusion narrows them.
- Editing a rule in place and renaming a manual program are done through the [API](api.md).

Under the hood: [Interface](../agents/interface.md).
