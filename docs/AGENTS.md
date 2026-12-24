# Docs

The design record, a VitePress site. `architecture/` holds one page per area, `index.md` the homepage.

## Writing

- A diagram (Mermaid) or a table first, then a few lines of rationale at most.
- English, sentence case headings, no em dashes.
- Say what the design is and why. No incident stories, no history.
- A fact lives on one page, the others link to it.
- What is built and what is not is said in `architecture/roadmap.md` only.

## Working on the site

- `pnpm run docs:dev` serves it on http://localhost:4321, from the repository root.
- `pnpm run docs:build` must pass before a commit. It fails on a link to a missing page, not on a
  missing `#anchor`: check those when renaming a heading.
- Link between pages with relative `.md` paths (`lifecycle.md#state-machine`), so they also work on GitHub.
- A page starts with a `description` in its frontmatter, then its `# Title`.
- A new page goes in the sidebar of `.vitepress/config.mts`, whose order is the reading order.
- `architecture/search.md` is read by an integration test, which runs every query on it.
