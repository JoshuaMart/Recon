---
description: How web/ is organized, how the build is embedded and served, and the conventions of its code.
---

# Interface

The SvelteKit application in `web/`, and `internal/ui`, which serves it. What the screens are for is in the
[guide](../guide/interface.md).

## From source to binary

```mermaid
flowchart LR
  W[web/src] -->|vite build| B[web/build]
  B -->|make ui| D[internal/ui/dist]
  B -->|Dockerfile| D
  D -->|go:embed| G[recon binary]
```

- `internal/ui/dist` is not in git, only its `.gitkeep` is, so `go build` works without Node. A binary built
  that way answers `503` on every page, with the command to run.
- `make ui` does not rebuild the binary. The image builds its own interface and ignores a local one.
- It is a single page application: no server rendering, no prerendering, `index.html` as the fallback.

## How it is served

`Handler` in `internal/ui/ui.go`:

| Path | Answer |
|---|---|
| a file of the build | the file, cached forever under `_app/immutable/` |
| no such file, with an extension | `404`: a stale chunk must fail loudly rather than load a page as a script |
| anything else | `index.html`, never cached without a check |

Two consequences: **a page's path must not end with something like `.com`**, which reads as a missing file,
and a page must not sit at `/runs/{id}/targets` or `/runs/{id}/report`, which belong to the
[API](api.md#routes-a-job-calls).

## CSP and the boot script

Titles, headers and screenshots written by targets are shown here, so the policy allows nothing from
elsewhere. `policy` builds it at startup from the embedded `index.html`.

| Allowed | Why |
|---|---|
| scripts from the instance, and the inline boot script by its hash | SvelteKit starts the application with one inline script, which changes with each build |
| inline styles | `style` attributes, starting with the one in `app.html` |
| `data:` images, no `data:` font or script | `assetsInlineLimit: 0` in `vite.config.ts` keeps every asset a file |

- The hash covers `<script>` tags without attributes only. An inline script with one is blocked.
- Nothing loads from a CDN: fonts are npm packages, icons are inline SVG.
- **`make ui-dev` sends no CSP.** Check anything touching scripts, fonts or assets on the embedded build.

## Working on it

`make ui-dev` serves on :5173 and proxies `/api` to `localhost:8080`. The proxy replaces `Origin` with that
address, since a write with the cookie must come from `public_url`. With another `public_url`, reads work and
writes answer `403`: change `api` in `vite.config.ts`.

The adapter and the rest of the SvelteKit configuration are in `vite.config.ts`: there is no
`svelte.config.js`.

## Structure

| Path | Holds |
|---|---|
| `src/routes/` | one folder per screen: `+page.svelte` reads and writes, the components beside it are its blocks |
| `src/lib/api.ts` | the only way to call the API, and what to say of a refusal (`message`) |
| `src/lib/links.ts` | the address of a search, query strings, screenshot URLs |
| `src/lib/types.ts` | the answers, written by hand: nothing checks them against Go |
| `src/lib/query.ts` | splitting and editing a query as text, and what a filter holds in it |
| `src/lib/filters.ts` | the filters of the search screen (facet, title, field) and of the feed |
| `src/lib/params.ts`, `src/lib/sort.ts` | the filters of a list in the address; its rows sorted by a column |
| `src/lib/change.ts` | what moved in a change (`parts`), whether its short form leaves something out (`isCut`), the feed by day and asset (`byDay`), a lineage step as text, the kinds of change |
| `src/lib/config.ts` | the groups of the Settings screen, a value in words and as written, what changed, finding a setting |
| `src/lib/recon.ts` | queuing a recon and saying what came of it |
| `src/lib/unseen.svelte.ts` | the one state shared between screens, the unseen count |
| `src/lib/components/` | what more than one screen uses, and the activity panel |
| `src/app.css` | the colors, and the shared classes: `panel`, `badge`, `chip`, `mono`, `num`, `small`, and those of a list: `wide`, `fill`, `toolbar`, `stack` |
| `src/controls.css` | the shared controls: `btn`, `seg`, `input`, `select`, the focus ring |

## Conventions

- Svelte 5 runes: `$state`, `$derived`, `$effect`, `$props`. No stores.
- Import from `#lib/x.ts`, extension included, never `$lib`.
- Call the API through `api`. On a `401` it goes to the sign-in page and **returns a promise that never
  settles**, so no screen shows an error on its way out. Do not wait on it to release something global.
- `/api/health` is the exception, read with `fetch`: it is public, and its `503` still has a body.
- Search and Changes read their query from the URL and change it with `nav`. Settings reads `section`
  from the URL and falls back to Overview for a missing or unknown value. Its links keep the page mounted
  so changing sections preserves an unfinished rename, the groups opened, the filter of the configuration and the
  notification refresh timer. A failed
  refresh keeps the last list visible.
- Programs, Wildcards and Runs keep their filters in the address with `param` and `setParams`, which replaces the
  entry: a filter is not a page to go back to. **A text field is typed into a local value first** and read back only
  when arriving on the page: read from the address, a slow navigation would undo a letter.
- A list page is `page wide fill` with its rows in a `table-wrap`: the title and the column names stay, the rows
  scroll. `table.stack` turns a row into a block on a small screen. A cell then takes its name from `data-label`,
  `act` puts it in the corner and `blank` hides it.
- A read that a newer one may overtake takes a `ticket` and drops its answer when it is no longer the last
  (Search, Changes, and the pages with an ID in their address, which stay mounted from one ID to another).
- After a write, load again rather than patching the local copy. The triage panel is the exception, its answer
  is the new row.
- A checkbox or a list that writes on change is put back by hand when the write is refused: Svelte does not
  touch it, since the stored value did not move.
- `More` loads the next page as the bottom nears. **After a failure it waits for a click**: asking again at once
  would loop on an API that is down. So `onmore` must reject, not swallow the error.
- Data from a target is text. There is no `{@html}`, and there must be none.
- `ResponsiveNav.svelte` keeps one list of links at all widths. On narrow screens the button reveals
  the list. Escape returns focus to the button. A route change or moving outside closes the list. What the closed
  menu hides and must still say goes in `badge`.
- `Popover.svelte` is the browser's own popover, a sheet at the bottom on a narrow screen. It empties its content
  only once closed: emptied while closing, it would have no focus to give back.
- **The query text is the only state of the filters.** `picked` reads what a filter holds, `choose` rewrites it, and
  `others` gives the terms no filter shows. Each piece of a query is shown once, by a filter or as a term.
- One dark theme. Pair colors with words. Both menus mark the current link with `aria-current`.
  The login artwork is decorative, local and independent of the API.

- **A `details` tells of every opening, even one asked by the page.** `setOpen` in `Configuration.svelte` keeps only
  what differs from the current state: storing the rest would freeze the groups, which no longer follow the width.

## Lists kept in step by hand

`server.test.ts` reads both sides and fails when one of the lists below misses an entry. `types.ts` has no such
guard.

| In `web/` | Must follow |
|---|---|
| `quote` in `query.ts` | `Quote` in `internal/search/ast.go`: a term built here must be one the server reads the same |
| `changeKinds` in `change.ts` | `ChangeKinds` in `internal/search/feed.go` |
| `filters` in `filters.ts` | `facets` in `internal/search/facets.go`, name and field. A facet missing here is not shown |
| `states` in `assets/[id]/TriagePanel.svelte` | `triageStates` in `internal/api/triage.go` |
| `groups` in `config.ts` | the configuration. A setting missing here still shows, under Other |

Build a term with `quote`, never by hand: a tag or a name with a space becomes two terms.

## Pitfalls

- **The runs a screen knows are the last 100.** Wildcards takes its "running" and "queued" marks from them:
  past 100, a row loses its mark. The API still refuses a second recon.
- **"Scan the oldest" does not call `POST /api/wildcards/recon`.** It queues the rows shown one by one, so
  that what the filters hide is never scanned, and orders them by last recon itself, whatever the table is sorted by.
- **A change holds the whole observation, before and after.** `parts` compares them key by key. It skips
  `technologies`, which have changes of their own, and compares the last hop of a `chain`, the page seen. It puts the telling keys first itself:
  `jsonb` gives them back in an order of its own, and only the first four are shown. `Moved.svelte` draws them for the
  feed and the timeline, and the timeline alone can show them all (`full`).
- **`last_checked_at` of the current state is written for hosts only.** `Checks.svelte` dates the last probe from the
  layers, which every asset has. The layer of a render is `fingerprint`, shown as "render".
- **`header_names` covers every hop, `headers` the last one only.** An empty value is a header whose value changes on
  every request.
- **Each filter in use costs one more facets request**, on the query without it: counted with its own values, it
  would not list the others it could also keep. Results do not wait for them.
- **Opening an asset writes**: it marks it as seen, then refreshes the unseen count.
- The header reads health every 30 seconds, and names only the database, the sync and the browsers. The rest of what
  fails is in the activity panel.

## Tests

`make ui-check` checks types and runs `src/lib/*.test.ts` with `node --test`, so with no dependency: how a
query is cut, edited and corrected, what a filter reads and writes in it, that `quote` prints like the Go one, what moved in a change and when it is cut, the feed by day, the evidence of a technology, how a list sorts, the settings no
group names, how a setting is found, shown and compared with its default, Go durations, ages and sizes, the address of a search, and that the lists copied from the server
follow it. A module tested there cannot import `api.ts`, which needs
SvelteKit. The screens have no test. `internal/ui/ui_test.go` guards the fallback,
the cache headers, the missing chunk, the policy with the hash of the boot script and the missing build, on a
made up page and not on the real build.
