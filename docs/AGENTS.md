# Docs

A VitePress site in three sections, each with one reader and one question:

| Section | Reader | Answers |
|---|---|---|
| `guide/` | the owner | What does this brick do, why, what do I set, what should I expect? |
| `agents/` | a coding agent | What must I know before touching this, that the code does not say at a glance? |
| `roadmap/` | both | What is left: next work, open TODOs, known limitations |

## Writing

- English, plain and short. Sentence case headings, no em or en dashes, no filler, no marketing.
- A Mermaid diagram or a table before prose.
- The present tense, about what the code does today. No history, no incident stories, no "phase N". What
  does not exist yet is in `roadmap/` only.
- A fact lives on one page, the others link to it.
- Every statement was checked in the code. Values that are settings are given with their setting's name.

### `guide/`: one page per brick, 300 to 800 words

What it does and why, how it fits with the rest, what can be set, what it refuses to do. No package,
function, table or column name: those go in `agents/`. The search language and the API are references,
and may be longer. When a brick has an `agents/` page, end with `Under the hood: [title](../agents/x.md)`.

### `agents/`: at most about 1200 words

- Contracts, invariants, ordering, transactions, locks, pitfalls, the reason behind a surprising choice.
- Point to a file or a function (`internal/runs/remote.go`, `JobArgs`), never to a line number, and never
  copy a list the code already holds (columns, routes, settings): it goes stale.
- Start with one sentence saying what the page covers and a link to its guide page.
- End with **Tests**: what guards the invariants, and what has no test.

## Working on the site

- `pnpm run docs:dev` serves it on http://localhost:4321, from the repository root.
- `pnpm run docs:build` must pass before a commit. It fails on a link to a missing page, not on a
  missing `#anchor`: check those when renaming a heading.
- Link between pages with relative `.md` paths (`verification.md#states`), so they also work on GitHub.
- A page starts with a `description` in its frontmatter, then its `# Title`.
- A new page goes in the sidebar of `.vitepress/config.mts`, whose order is the reading order.
- `guide/search.md` is read by an integration test, which runs every query on it.
- `guide/code-size.md` counts the lines at build time (`code-size.data.mts`). A new package must be added
  to a brick there, or the build fails.
