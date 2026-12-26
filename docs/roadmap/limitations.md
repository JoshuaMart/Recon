---
description: What Recon does not do well, or not at all, and is accepted for now.
---

# Known limitations

What to know before trusting an answer. These are accepted as they are; what should change is in the
[TODO](todo.md).

## Coverage

| Limitation | Consequence |
|---|---|
| Only names are scanned | a CIDR scope starts no scan, an address you add is never probed, nor a URL on an address |
| Only the first 200 names of a certificate or a page are read | a longer list loses its end |
| A page that names a new host at each visit adds one each time | sharded or generated names pile up as candidates until their curve ends |
| Only `discovery.ports` are scanned | a declared URL on another port is never measured, so never rendered |
| A host silent on the first ports is not scanned on the others | a new one that listens on 9443 alone is missed. Add the port to `discovery.first_ports` |
| More than 12 open ports on a host | taken for a host that accepts everything: a port that does not answer over HTTP is no service, a real database included. The port stays in the host's stored scan, which no page shows |
| A certificate missed is missed | what was issued while the feed was down, or while Recon was too busy to write, is not read later. A recon covers it |
| A connected feed that says nothing reads as healthy | look at the counts of the activity panel |
| A certificate for a known name that is not archived changes nothing | an inactive host waits for its weekly probe |
| Names added by a rule, a mention or by hand wait for verification | with it off, they are never probed |

## Scope

| Limitation | Consequence |
|---|---|
| A host that resolves into an excluded network stays in scope | exclude the name too |
| A port cannot be excluded | excluding `https://x.example.com:8443/` takes out the URLs under it, not the service |
| Some spellings end up untracked | `api-*.example.com`, `https://*.example.com/`: add a local rule |
| Public suffixes are not checked | `*.co.uk` is accepted as a wildcard |
| The sync refuses an answer that drops programs, not one that drops scopes | an answer keeping every program and losing most of their scopes is applied |
| The same apex twice is scanned twice | in two programs, or once synced and once local |

## Runs

| Limitation | Consequence |
|---|---|
| One FastRecon, one run at a time | a fresh name waits for the recon in progress. [Scaleway](../guide/runs.md) avoids it |
| A run cannot be cancelled | it ends, or reaches its deadline |
| A job's report over 64 MB is refused | its scan is lost: split the perimeter |
| Reports are written one at a time | a very large one delays the others by a few minutes |
| Recon down for more than a minute loses the reports posted meanwhile | their jobs give up after 1 to 2 minutes, and a recon is not started again |
| A slow Scaleway API delays the whole queue | its calls are made one after the other, between two starts |
| A job started just before a crash may be unknown to Recon | it can be neither watched nor stopped. Its report is still taken |
| Two reports at once can deadlock | same program, shared addresses, or a report and a sync: PostgreSQL drops one. The report of a job is tried again, not that of a run on `serve` |

## Verification and rendering

| Limitation | Consequence |
|---|---|
| A host refused once, then filtered, stays `flapping` | probed in full every day, never archived |
| A candidate service never expires | an open port that speaks no HTTP stays `candidate` as long as its host answers |
| Without a browser, no service becomes `unobservable` | they stay `active` |
| One browser down stops the renders | they are spread over all of `render.browsers`, and wait until each one answers |
| A page is read inside Recon | one that crashes a detection of the Fingerprinter takes Recon down with it, and is rendered again at the restart |
| Politeness is per name, not per address | many domains on one server can be rendered at once |
| Values that change by themselves are changes | rotating DNS addresses, a title with a date: one change each time |
| Screenshots are compared with the last one only | a page alternating between two looks stores each switch |

## Search, changes and alerts

| Limitation | Consequence |
|---|---|
| Most fields have no index | fine for one person's inventory, slower as it grows |
| An export stops at 100,000 rows without saying so | an error midway also gives a shorter file |
| The changes feed filters on the asset as it is now | not as it was when it changed |
| Changes written while you mark an asset as seen can be hidden | those of a report being taken at that moment |
| An alert that cannot be evaluated is only logged | over 100,000 matches, for instance |
| Every pass runs every alert over the whole inventory | as often as every 10 seconds while renders flow |
| A message can arrive twice | a crash right after it was sent |

## Operating it

| Limitation | Consequence |
|---|---|
| One process | a second instance would fail the first one's runs |
| Screenshots are not backed up | the next renders take new ones |
| GeoLite2 files are neither downloaded nor refreshed | replace them, then restart |
| Images follow moving tags and are not pulled by `make up` | see [Updating](../guide/operations.md#updating) |
| A session cannot be revoked alone, and sign-in has no rate limit | a new API key ends them all |
| Browsers can reach private addresses of the host's network | they are cut from Recon and its database only |
