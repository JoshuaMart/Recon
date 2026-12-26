---
description: When a page is opened in a browser, what that gives, how renders are paced, how screenshots are kept, and the settings.
---

# Rendering

FastRecon tells whether something answers, cheaply. The Fingerprinter, a library in Recon, opens the page in
a real browser: it is slow, and it is the [only source](principles.md#p4-one-producer-per-value) of technologies, versions and
screenshots.

```mermaid
flowchart LR
  A[new or changed<br/>web service] --> Q[(renders due)]
  B[you: Render now] --> Q
  C[21 days since<br/>the last one] --> Q
  Q -->|paced| F[Fingerprinter]
  F --> T[technologies<br/>and versions]
  F --> H[headers, cookies,<br/>scripts, favicon]
  F --> S[screenshot]
```

## When a render happens

| Trigger | Priority |
|---|---|
| you click **Render now** | high |
| a service answers HTTP for the first time, whatever the status code | normal |
| its HTTP answer changed: status, title, server, redirects, certificate | normal |
| 21 days since the last render | low |
| the Fingerprinter moved to a new major version: everything already rendered | low |
| the asset is back in scope, or its program active again: within the hour | low |

High goes first, then the oldest. Several triggers on one service still make one render.

What is rendered: in-scope services that answered HTTP, at their root, and the URLs you declared, as
written, once their service answers. A paused program, an archived asset or a port that speaks no HTTP is
never rendered.

## What it gives

| Kept | Use it with |
|---|---|
| status and title of the page | `page_status:`, `page_title:` |
| technologies, with version, category and the evidence of each detection | `tech:`, `category:`, `waf:` |
| redirect chain and headers | `redirect:`, `header:` |
| cookie names, script hashes, favicon hash | pivots to assets that share them |
| third-party hosts and web sockets the page opened | `external:`, `websocket:` |
| robots.txt, llms.txt, sitemap | `has:` |
| screenshot | the asset page and the grid |

The filters are described in the [search language](search.md). Cookie values are never stored, and values
that change on every request (dates, request ids, cache status, nonces) are removed, so two renders of the
same page compare equal.

From the second page seen on, each technology added, removed or moved to another version is a
[change](notifications.md). Any other difference is one `render_changed`. Going from `1.24` to `1.24.0` is
marked as a gain in precision, not an upgrade.

### The status shown

Many sites refuse a plain probe and open for a browser, or the reverse. The lists show the status and title the browser
got.

| Case | Shown |
|---|---|
| the browser got a page | its status and title |
| no render yet, or the browser never got an answer from this service | the probe's |
| the service sends to another host, or from HTTP to HTTPS | the redirect: the page is the other service's |

When the two differ, the lists give the probe's beside it, as in `200` `probe 403`, and the asset page details both.
That gap is often a filter against bots. `status:403 page_status:2xx` finds the sites that refuse the probe only.

## Pacing and politeness

A recon can bring a thousand services at once. They wait, and nothing is lost on a restart.

| Rule | Value |
|---|---|
| renders at once | `render.concurrency`, over all the browsers |
| per host | 2 at once |
| per registrable domain | 4 at once |
| a browser down or faulty | renders pause 30 seconds, then the browsers are asked again |

A target held back by these limits does not block the others behind it. The activity panel shows the
renders in flight, the limit and the queue by priority.

Around the page itself, a render sends the site a few more requests: a page that does not exist, known paths,
robots.txt, the favicon. Those that do not go through a browser leave from Recon, and never go to a network
it is on.

## When a render fails

| What happened | Effect on the asset | Next render |
|---|---|---|
| the target did not answer the browser | one inconclusive result, never a step toward `inactive` | 6 h, doubled each time, up to 21 days |
| the page came back without a screenshot | the rest is kept | same as above |
| the page redirects elsewhere, to a login for instance | kept without a screenshot | 21 days |
| a browser was down | none | still due |
| the render failed on this page 3 times in a row, the browsers answering | none: the target was not measured | same as above, and the others go on |

## Screenshots

- A screenshot that looks like the previous one is dropped, so an unchanged page is stored once.
- The last 3 are kept per asset, each with a 320 pixel thumbnail. Older ones are deleted, the
  render itself stays in the history.
- Files are on the local disk. The settings page shows the space used, thumbnails not counted.
- A [notification](notifications.md) is sent when the disk passes the threshold.

## Settings

| Setting | Default | |
|---|---|---|
| `render.browsers` | empty | the address of each Chrome, `http://host:9222`. Empty: renders stay due and stored screenshots are not served |
| `render.user_agent` | `Recon/1.0` | what targets see, for a program that asks for its own |
| `render.concurrency` | `20` | each takes about three pages of a browser. The production stack uses 10 |
| `render.timeout` | `90s` | one render |
| `render.page_timeout` | `30s` | the loading of one page of it. Shorter, slow pages lose their screenshot |
| `render.periodic` | `504h` | next render after a success, and the longest retry |
| `render.retry` | `6h` | first retry |
| `screenshots.dir` | `/data/screenshots` | |
| `screenshots.quality` | `70` | JPEG quality of the image and its thumbnail |
| `screenshots.keep` | `3` | per asset |
| `screenshots.disk_threshold` | `0.9` | share of the disk in use |

The limits per host and per domain, the 30 second pause and what counts as the same image are fixed in the
code. Periods vary by ±10 %.

Under the hood: [Rendering](../agents/rendering.md)
