---
description: Every change is recorded and shown in the interface. Only a few events send a message.
---

# Changes and notifications

**Every change is in the interface, and very few leave it**, because too many messages means none gets
read ([P5](principles.md#p5-notify-the-essential-show-the-rest)).

```mermaid
flowchart LR
  I[reports, renders,<br/>scope, certificates] --> C[changes feed]
  I --> S{enters an alerting<br/>saved search?}
  E[a recon ends, a certificate name<br/>goes live, a component fails] --> W
  S -->|yes| W[window, one message<br/>per group]
  W --> D[Discord, webhook]
```

## The changes feed

| Change | Recorded when |
|---|---|
| `new_asset` | an asset enters the inventory |
| `lifecycle_changed` | an asset moves from one [state](verification.md) to another |
| `scope_changed` | a rule moves an asset in or out of scope |
| `dns_changed` | a host's addresses, CNAME chain or resolution differ |
| `port_opened`, `port_closed` | a port of a known host opens or closes. One a sweep could not check, as everything timed out, is not closed |
| `http_changed` | a service's status, title, server or final URL differs, or it stops answering |
| `tech_added`, `tech_removed`, `tech_version_changed` | a render finds other technologies than the one before |
| `render_changed` | a render differs from the last page seen on anything else: redirects, headers, scripts, favicon |

The first look at an asset records `new_asset` only, not each port, page and technology found on it.

The feed is newest first, and takes the [search language](search.md) plus one field of its own, `change:`:

```text
tech:wordpress change:tech_version_changed
program:acme* change:port_opened,port_closed
```

| View | Shows |
|---|---|
| **Unseen** (the default) | changes newer than your last look at their asset, ignored assets left out |
| **All** | every change |

Opening an asset marks all its changes as seen. **Mark as seen** does the same for every asset behind the
unseen changes of the current query. The navigation counts what is unseen, up to 1000.

## What sends a message

| Event | Sent | Holds |
|---|---|---|
| **A recon ended** | at once | hosts, new hosts and new services, or why it failed |
| **Names from certificates serve HTTP** | 5 minutes after the first one, one message per program | the services, with status and title |
| **An alerting saved search has new matches** | 15 minutes after the first one, one message per search | the assets, with the status and title [shown](rendering.md#the-status-shown) |
| **A component is failing** | once, after `notify.broken_after` | which one, and why |
| **It is back** | once | which one |

A window starts at its first event and takes whatever arrives before it closes. A message lists ten items,
then how many more there are.

The components watched, once a minute, are those you configured: FastRecon, the browsers, the scope
sync, the certificate feed, and the disk of the screenshots (`screenshots.disk_threshold`).

Nothing else notifies. If a port that opens or a technology that changes matters to you, make it a saved
search with an alert.

## Saved search alerts

Turn on **Alert** on a [saved search](search.md#saved-searches), in **Settings**. You are told about each
asset that **enters** its result.

| Case | What happens |
|---|---|
| the alert is turned on | what already matches is recorded without a message |
| its query or view is changed, through the [API](api.md) | it starts over, silently |
| an asset leaves the result, then comes back | it notifies again |
| the search matches more than 100 000 assets | it is not evaluated, and the log says so |

Alerts are evaluated shortly after each report and each render, and every 15 minutes for the queries whose
result moves with time, such as `first_seen:<24h`.

## Channels

| Channel | Receives |
|---|---|
| Discord | the message in a code block, then its link, so a target's title renders nothing and mentions no one |
| Webhook | a `POST` with a JSON body: `kind`, `title`, `items`, `more`, `link`, `text` |

`kind` is `recon_finished`, `ct_live`, `saved_search`, `broken` or `recovered`. `text` is the whole message.

A channel that fails is tried again after 1 minute, 5 minutes, then every 15 minutes, 6 attempts in all. A
channel that has the message does not get it twice because the other failed. **Settings** lists the last 30
notifications and what became of each, with or without a channel.

## Settings

Channels are set in the configuration, not in the interface, which never shows their value.

| Setting | In `.env` | Default | Is |
|---|---|---|---|
| `notify.discord_url` | `DISCORD_WEBHOOK_URL` | none | a Discord webhook URL |
| `notify.webhook_url` | `WEBHOOK_URL` | none | any `http` or `https` URL |
| `notify.webhook_header` | `WEBHOOK_HEADER` | none | one header sent with each webhook call, as `Name: value` |
| `notify.broken_after` | | `5m` | how long a component fails before it is announced, at least `1m` |

The windows, the number of items and the retries are fixed. The links in messages use `public_url`.
More in [Configuration and operations](operations.md).

Under the hood: [Notifications](../agents/notifications.md)
