<p align="center">
  <img src="docs/public/logo.svg" width="96" alt="Recon">
</p>

<h1 align="center">Recon</h1>

<p align="center">
  <img src="https://img.shields.io/badge/Go-1.27-111111?style=for-the-badge&logo=go&logoColor=00ADD8" alt="Go 1.27">
  <img src="https://img.shields.io/badge/SvelteKit-3-111111?style=for-the-badge&logo=svelte&logoColor=FF3E00" alt="SvelteKit 3">
  <img src="https://img.shields.io/badge/PostgreSQL-18-111111?style=for-the-badge&logo=postgresql&logoColor=4169E1" alt="PostgreSQL 18">
  <img src="https://img.shields.io/badge/Docker-111111?style=for-the-badge&logo=docker&logoColor=2496ED" alt="Docker">
</p>

<p align="center">
  <strong>Personal attack surface management for bug bounty.</strong><br>
  Find assets the others miss, find them first, and query them precisely.
</p>

<p align="center">
  <a href="#quick-start">Quick start</a> ·
  <a href="#how-it-works">How it works</a> ·
  <a href="#development">Development</a> ·
  <a href="docs/index.md">Documentation</a>
</p>

Recon keeps an inventory of every program you hunt on, keeps it fresh, and makes it searchable:

```
tech:nginx@<1.25 status:2xx port:8080,8443 -cdn:cloudflare
```

## Quick start

You need Docker with Compose v2, make, and a key that reads the Fingerprinter: its repository is private, so
[only its owner can build Recon](docs/guide/operations.md#the-fingerprinter-key) for now.

```sh
git clone https://github.com/JoshuaMart/Recon.git && cd Recon
cp .env.example .env
```

Set three values in `.env`, each from `openssl rand -hex 32`: `POSTGRES_PASSWORD`, `RECON_API_KEY` and
`FASTRECON_API_TOKEN`. Then:

```sh
make up
```

Open <http://localhost:8080>, sign in with `RECON_API_KEY`, add a program with a wildcard, and start a
recon on it.

| To | Set in `.env` |
|---|---|
| Sync your programs from the platforms | `SCOPES_EXTRACTOR_URL`, `SCOPES_EXTRACTOR_API_KEY` |
| Get notified | `DISCORD_WEBHOOK_URL` or `WEBHOOK_URL` |
| Keep known hosts fresh | `VERIFICATION_ENABLED=true`: probes every in-scope host of every active program |

## How it works

```mermaid
flowchart LR
  SE[ScopesExtractor] -->|scopes| R[Recon]
  CT[certstream] -->|new certificates| R
  R <-->|runs| FR[FastRecon]
  R <-->|renders| CH[Chrome]
  R <--> DB[(PostgreSQL)]
```

| Service | Role |
|---|---|
| [ScopesExtractor](https://github.com/JoshuaMart/ScopesExtractor) | Program scopes from YesWeHack, HackerOne, Intigriti and Bugcrowd. Optional, runs apart |
| [FastRecon](https://github.com/JoshuaMart/FastRecon) | Enumeration, DNS resolution, port scan, HTTP probe |
| Chrome | Opens the pages. The [Fingerprinter](https://github.com/JoshuaMart/Fingerprinter), a library in Recon, drives it: technologies, versions, screenshot |
| [certstream-server-go](https://github.com/d-rickyy-b/certstream-server-go) | Certificate Transparency feed |

Everything but ScopesExtractor starts with `make up`. Production, on a VPS behind Traefik, is in
[Configuration and operations](docs/guide/operations.md#the-two-stacks).

## Development

You need Go 1.27, Node.js 24, pnpm, golangci-lint and sqlc.

```sh
make check               # lint, unit tests, generated code, interface
make test-integration    # needs Docker
make ui-dev              # the interface with reload, on :5173
pnpm run docs:dev        # the documentation, on :4321
make help                # everything else
```

The [guide](docs/guide/index.md) says what each brick does and what you can set, the
[roadmap](docs/roadmap/index.md) what is left. Coding agents start with [AGENTS.md](AGENTS.md).
