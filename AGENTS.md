# Recon

Personal attack surface management for bug bounty: one user, one instance. Recon keeps an inventory of
every program hunted on, keeps it fresh, and makes it queryable through a filter language.

## Before a change

1. Read [`docs/guide/principles.md`](docs/guide/principles.md): every decision answers to it.
2. Read the page of the area you touch in `docs/agents/` (see [Code map](#code-map)): the invariants and
   pitfalls the code does not show. [`docs/agents/architecture.md`](docs/agents/architecture.md) first.
3. Check [`docs/roadmap/todo.md`](docs/roadmap/todo.md): the odd behavior you found may be a known bug.

`docs/index.md` says what is in and out of scope, `docs/guide/glossary.md` what a term means.

## Rules

- The docs and the code change in the same commit: the page in `docs/agents/`, the one in `docs/guide/` if
  the owner sees the difference, and `docs/roadmap/` for what is settled or found.
- A structural decision goes into the docs first, then into code.
- A test that does not contain the discriminating case measures nothing: check it fails without the fix.
- A Go file stays under 400 lines and a function under 25 of cognitive complexity (the linter enforces both): split
  by what the code does, not by size.
- Configuration is read only in `internal/config` (the linter enforces it). `config.example.yml` lists
  every setting with its default (a test checks it).
- SQL lives in `db/queries`. Run `make sqlc` after changing it or a migration, never edit
  `internal/store/sqlcgen` by hand.
- Never start a recon, or turn verification on, against real targets unless asked: both send traffic to
  every in-scope host.
- ScopesExtractor, FastRecon and certstream are separate services. Recon never embeds them, and they never
  reach its database.
- The Fingerprinter is a library, which only `internal/fingerprint` drives: the other packages know its result
  types (`model`), nothing else of it.
- UI copy is in English, sentence case headings, no em dashes. The docs have [their own rules](docs/AGENTS.md).

## Commands

| Task | Command |
|---|---|
| Validate a change | `make check`: vet, lint, unit tests, sqlc diff, UI types and tests |
| Integration tests | `make test-integration`, needs Docker |
| One package | `go test ./internal/search/`, with `-tags integration` for its integration tests |
| Local stack | `cp .env.example .env`, fill it in, `make up` |
| Network isolation | `make verify-isolation`, on the running stack |
| Interface with reload | `make ui-dev`: :5173, against the API on :8080 |
| Interface into the binary | `make ui`, then rebuild |
| Docs | `pnpm run docs:dev`: :4321, and `pnpm run docs:build` before committing a doc change |
| Everything else | `make help` |

The secret scan runs before each commit once `git config core.hooksPath .githooks` is set.

## Code map

One Go binary (`cmd/recon`) holds the API, the embedded interface and the loops. Loops never call each
other: they communicate through the database.

| Path | Holds | Read in `docs/agents/` |
|---|---|---|
| `internal/scope` | rules, matching, the ScopesExtractor sync | `scope.md` |
| `internal/ingest`, `internal/inventory` | reports to assets, observations and changes | `ingestion.md` |
| `internal/canon`, `internal/enrich` | canonical names; ASN and country | `ingestion.md` |
| `internal/runs` | run queue, scheduler, the `serve` and `scaleway` runners, run tokens | `runs.md` |
| `internal/lifecycle` | state machine and backoff, pure functions | `lifecycle.md` |
| `internal/ct` | Certificate Transparency reader, matcher and writer | `ct.md` |
| `internal/render`, `internal/fingerprint` | render dispatcher; the Fingerprinter library, versions, screenshots | `rendering.md` |
| `internal/search` | parser, AST, SQL compiler, facets, feed, export | `search.md` |
| `internal/notify` | outbox, channels, saved search alerts, health checks | `notifications.md` |
| `internal/api` | HTTP handlers, authentication | `api.md` |
| `internal/ui`, `web/` | the embedded build; its SvelteKit source | `interface.md` |
| `internal/store`, `db/` | pool, generated queries; migrations and SQL | `data-model.md` |
| `internal/config`, `deploy/compose` | settings; both stacks, Dockerfile, backup, isolation check | `deployment.md` |

## Pitfalls

- **Search examples are tests.** The integration suite runs every query of `docs/guide/search.md`:
  a new example there must work.
- **Verification is off in both Compose stacks** (`VERIFICATION_ENABLED`), on by default in the config.
- **CT candidates bypass both switches.** `candidate` runs probe them even with verification off, and
  always on `serve`, even with the `scaleway` runner.
- **The CT reader only matches in memory.** A separate writer does the database work, so the feed never
  waits on PostgreSQL.
- **A saved search's first pass is silent:** it records its matches without notifying.
- **The UI's CSP allows one inline script**, the boot script, by hash. Any other inline script is blocked.
- **In `web/`, import from `#lib/x.ts`**, extension included, not `$lib`.
