---
description: The query language over the inventory, with every field, version ranges, views, facets, pivots, exports and saved searches.
---

# Search language

One line of text selects assets, in the spirit of Shodan or GitHub search:

```
tech:nginx@<1.25 status:2xx port:8080,8443 -cdn:cloudflare
tech:wordpress@5.0..6.1 program:acme* first_seen:<7d
(status:401 OR status:403) has:favicon -triage:ignored
```

Terms side by side must all match. An empty query matches everything, out of scope and archived assets
included: add `scope:in -state:archived` to leave them out.

## Operators

| Syntax | Meaning | Example |
|---|---|---|
| `field:value` | equals, ignoring case | `server:nginx` |
| `field:val*` | glob, `*` is the only wildcard | `title:*admin*` |
| `field:"a b"` | quoted value | `title:"Sign in"` |
| `field:a,b` | any of | `port:80,443` |
| `field:>n` `>=` `<` `<=` | comparison, on numbers, dates and versions | `asn:>64511` |
| `field:a..b` | inclusive range, on numbers and versions | `status:400..499` |
| `field:/re/` | regular expression, ignoring case, `\/` for a slash inside it | `host:/^dev[0-9]+\./` |
| `-term` or `NOT term` | negation | `-cdn:*` |
| `has:field` | the asset carries the thing | `has:screenshot` |
| `a OR b`, `( )` | alternative, grouping | `(port:9200 OR port:5601)` |

- `OR` and `NOT` are upper case. `OR` binds less than the space, so `port:80 OR port:443 status:200` reads as
  `port:80 OR (port:443 status:200)`.
- Quote a value holding a space, a comma, a parenthesis, `@` or two dots in a row, or starting with `<`,
  `>` or `/`. Inside quotes, `\"` is a quote and `\\` a backslash. A `*` stays a wildcard.
- **A negation keeps what has no value.** `-cdn:cloudflare` matches the assets behind another CDN and those
  behind none.
- A query holds at most 4096 bytes, a regular expression 200. Expressions run in PostgreSQL after
  a check by Go: what either refuses is an error, and `\b` does not mean the same to both.

### Dates

| Written | Means |
|---|---|
| `first_seen:<7d` or `first_seen:7d` | less than seven days ago |
| `last_seen:>30d` | more than thirty days ago |
| `first_seen:2026-10-01` | that day, in UTC |
| `first_seen:>=2026-10-01 first_seen:<2026-11-01` | the month of October |

Ages are in `m`, `h`, `d` or `w`. A date in a comparison is its midnight, so use `<` with the day after to
include a whole day. Dates take no `..` range. A full RFC 3339 time works too, quoted or not.

### Grammar

```text
query    = or
or       = and { "OR" and }
and      = unary { unary }                 implicit AND between terms
unary    = [ "-" | "NOT" ] atom
atom     = term | "(" or ")"
term     = "has:" name
         | "tech:" values [ "@" versions ]
         | field ":" values
values   = value { "," value }             comma = OR inside one field
value    = [ op ] literal | literal ".." literal | "/" regex "/"
versions = "?" | version { "," version }   ? = no version detected
version  = [ op ] number | number ".." number
op       = ">" | ">=" | "<" | "<="
literal  = word | "quoted string" | age | class
age      = number ( "m" | "h" | "d" | "w" )
class    = digit "xx"                      status only: 2xx, 4xx
```

## Technologies and versions

A version is bound to its own technology, so `tech:nginx@<1.25` never matches an asset because another
technology on it is older. After several names, the version applies to each.

A partial version stands for **every version it is a prefix of**: `1.24` is the interval from 1.24 up to,
not including, 1.25.

| Constraint | Matches | Does not match |
|---|---|---|
| `tech:nginx` | any nginx | |
| `tech:nginx@1.24` | 1.24, 1.24.0, 1.24.3 | 1.25.0, 1.2 |
| `tech:nginx@1.24.0` | 1.24.0 | 1.24, 1.24.1 |
| `tech:nginx@<1.25` | 1.24.9, 1.9 | 1.25, 1.25.1 |
| `tech:nginx@<=1.24` | 1.24.9 | 1.25.0 |
| `tech:nginx@>1.24` | 1.25.0, 2.0 | 1.24.9 |
| `tech:nginx@>=1.24` | 1.24.0, 1.30 | 1.23.9 |
| `tech:wordpress@5.0..6.1` | 5.0 to 6.1.x | 6.2 |
| `tech:php@7,8.0` | 7.x or 8.0.x | 8.1 |
| `tech:jquery@?` | jQuery with no readable version | |

Only the leading numbers of a version count: a suffix such as `-beta` is ignored. A technology without a
readable version matches only its bare name or `@?`.

## Fields

### Identity and state

| Field | Type | Example |
|---|---|---|
| `host` | text, the name or address | `host:api.*` |
| `apex` | a domain and everything under it, no wildcard | `apex:target.com` |
| `program` | text, the program's name or slug | `program:acme*` |
| `platform` | text | `platform:hackerone` |
| `kind` | `fqdn`, `ip`, `service`, `url` | `kind:service` |
| `scope` | `in`, `out`, `unknown` | `scope:unknown` |
| `state` | `candidate`, `active`, `flapping`, `inactive`, `unobservable`, `archived` ([states](verification.md)) | `state:active,flapping` |
| `source` | what first found it, `fastrecon`, `certstream`, `scopesextractor`, `manual`, `bbot`, `mentioned` ([in a certificate or a page](discovery.md#mentions)) | `source:manual` |
| `first_seen`, `last_seen` | date or age | `first_seen:<24h` |
| `last_changed` | date or age. Empty until something changes | `last_changed:<24h` |
| `triage` | `new`, `seen`, `interesting`, `ignored` | `triage:interesting` |
| `tag` | your tags | `tag:todo` |

### Network and HTTP, from FastRecon

| Field | Type | Example |
|---|---|---|
| `port` | number | `port:8080,8443` |
| `scheme` | text | `scheme:http` |
| `ip` | an address or a network the host resolves to | `ip:10.0.0.0/8` |
| `asn`, `asn_org`, `country` | number, text, two-letter code, of the first address with an entry in the [GeoLite2 files](operations.md) | `asn_org:*amazon*` |
| `cname` | any name in the CNAME chain | `cname:*.azurewebsites.net` |
| `cdn` | text, `*` for any | `cdn:cloudflare` |
| `status` | number or class, what the probe got | `status:3xx` |
| `title`, `server`, `final_url` | text, what the probe got | `final_url:*/login*` |

### The page, from the Fingerprinter

| Field | Type | Example |
|---|---|---|
| `page_status` | number or class, [as the lists show it](rendering.md#the-status-shown): the probe's until a render | `page_status:2xx` |
| `page_title` | text, on the same rule | `page_title:*login*` |
| `tech` | technology, with an optional version | `tech:jenkins@<2.440` |
| `category` | technology category | `category:"Web servers"` |
| `waf` | text, `*` for any | `waf:*` |
| `redirect` | any host in the redirect chain | `redirect:*.okta.com` |
| `header` | a header present on any hop | `header:x-powered-by` |
| `header.<name>` | the value of a header, on the last hop | `header.x-powered-by:PHP*` |
| `cookie` | a cookie name | `cookie:JSESSIONID` |
| `script` | a script's SHA-256 | `script:9f86d0*` |
| `favicon` | the favicon's mmh3 hash | `favicon:-1293034` |
| `external` | a third party host the page contacted | `external:*.intercom.io` |
| `websocket` | a WebSocket URL the page opened | `websocket:wss://*` |

### `has:`

`has:` accepts `screenshot`, `favicon`, `robots`, `sitemap`, `llms_txt`, `tech`, `websocket`, `cname`,
`note`, `title`, `cdn` and `waf`, nothing else.
For another field, use its wildcard, as in `server:*`.

### What each kind of asset carries

A field an asset does not carry never matches, which is what makes a query come back empty when it asks one
asset for two things.

| Asset | Carries |
|---|---|
| host (`fqdn`) | `ip`, `asn`, `asn_org`, `country`, `cname`, `cdn` |
| address (`ip`) | its `host` only, so find it with that field and not `ip` |
| service | `port`, and once HTTP has answered `scheme`, `status`, `title`, `page_status`, `page_title`, `server`, `final_url`, `ip`, `asn`, `asn_org`, `country`, `cdn`. Once rendered: everything from the Fingerprinter |
| declared URL (`url`) | `port`, `scheme`. Once rendered: everything from the Fingerprinter |

- `cname:` is on hosts only: use it in the hosts view.
- `source:certstream` is on hosts only too. The services found on them later come from `fastrecon`.
- The service of a port that speaks no HTTP carries no `ip` and no `cdn`, and stays a `candidate`.

## Views

| View | Rows |
|---|---|
| **Services** (the default) | the matching services and declared URLs |
| **Hosts** | the hosts and addresses that match, or have a matching service, with these services listed |
| **Assets** (API only) | every matching asset, whatever its kind |

A query asking for a `kind` replaces the services view's own filter. Results are newest first.

In the hosts view, a host matches through itself or any one of its services. A negation alone, such as
`-tech:nginx`, is therefore true of nearly every host, since the host itself carries no technology. Add a
term only a service has: `-tech:nginx status:200`.

## Facets

The filters above the results list the most frequent values of the current result, at most 20 each: programs,
status classes, technologies, ports, CDN, lifecycle and triage. They write the query for you.

| Action | Writes |
|---|---|
| Pick two values of one filter | `page_status:2xx,4xx`, either matches |
| Exclude a value | `-cdn:cloudflare` |
| Use two filters | `page_status:2xx port:8443`, both must match |
| Type a value that is not listed | `tech:drupal*`, for programs, technologies, ports and CDN |

- A filter in use still lists its other values, counted as if it were not set.
- A filter shows plain values only. Anything else, such as `page_status:>400` or `tech:nginx@1.24`, is a removable term
  beside the filters. So is `status:`, since the **Status** filter reads the [status shown](rendering.md#the-status-shown).
- To ask for two technologies on one asset, type both terms: `tech:nginx tech:php`.
- A query with a top level `OR` is put in parentheses first, so what a filter adds narrows all of it.

## Pivots

A pivot is a value that links assets nothing else connects: a favicon, a script hash, a cookie name. The
asset page lists its own, with how many other assets and programs share each, and a click searches for it.
A value that links nothing is dimmed and listed last: shared by no other asset, or found in five programs
or more, like a public script or `PHPSESSID`.

## Export

| Format | Holds |
|---|---|
| URLs | one address per line, deduplicated. Assets that have none are left out |
| Hosts | one host per line, deduplicated |
| CSV | kind, key, URL, program, state, the probe's status and title, technologies, first seen, the status and title shown |
| JSON lines | one object per asset, with everything a result shows |

An export stops at 100 000 assets, without saying so. It lists the matching assets themselves: in the hosts
view, the matching services are not folded into their host. In CSV, a cell that a spreadsheet would run as a formula
starts with a `'`: titles are written by the targets.

### Without the HTTP duplicates

**Skip HTTP when HTTPS says the same**, in the **Export** menu, applies to the URLs and is on at first. The menu says
how many are left.

| The HTTP address | In the list |
|---|---|
| sends to HTTPS on the same host | left out |
| gives the same status and title as HTTPS | left out |
| answers something else, or sends to another host | kept |
| has no HTTPS among the results | kept |

## Saved searches

A query and its view (services or hosts) can be saved under a unique name. **Settings** renames it, deletes
it, and turns its [alert](notifications.md#saved-search-alerts) on.

| To watch | Query |
|---|---|
| Exposed Docker or Kubernetes | `port:2375,2376,6443,10250 -state:inactive,archived` |
| Old Jenkins | `tech:jenkins@<2.440` |
| New login pages | `title:*login*,"*sign in*" first_seen:<24h` |
| Open databases | `port:3306,5432,27017,6379,9200 -state:inactive,archived` |

The port examples exclude the dead rather than asking for `active`, because a service that speaks no HTTP
is never more than a `candidate`.

## Refusals

An unknown field, a bad value or a syntax error is an error that names what is wrong, and suggests the
closest field. It is never an empty result, which would read as an empty inventory.

The **Fields** button of the search box lists every field the server accepts.
[The API](api.md) serves the same list.

Under the hood: [Search](../agents/search.md)
