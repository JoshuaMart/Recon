---
description: From a clone to a first recon in the interface.
---

# Getting started

You need Docker with Compose v2, and make.

## 1. Configure

```sh
cp .env.example .env
```

Three values are required, each from `openssl rand -hex 32`:

| Variable | Is |
|---|---|
| `POSTGRES_PASSWORD` | the database password. It goes into a URL: keep to letters and digits |
| `RECON_API_KEY` | your one credential, for the interface and for scripts. At least 32 characters |
| `FASTRECON_API_TOKEN` | shared between Recon and FastRecon |

## 2. Start

```sh
make up
```

It builds Recon, starts every service and waits until they are healthy. Open `http://localhost:8080` and
sign in with `RECON_API_KEY`.

## 3. Run a first recon

1. In **Programs**, create a program.
2. Add a wildcard to its scope, for example `*.example.com`.
3. In **Wildcards**, scan it. The status in the navigation shows the run while it lasts.
4. In **Search**, the services appear once the run has ended, then their screenshots and technologies.

Recon sends traffic to real targets. Only add what you are allowed to test.

## 4. Turn on the rest

| To | Set in `.env` | Then |
|---|---|---|
| sync programs from the platforms | `SCOPES_EXTRACTOR_URL`, `SCOPES_EXTRACTOR_API_KEY` | [Programs and scope](programs.md) |
| keep known hosts fresh | `VERIFICATION_ENABLED=true` | [Verification](verification.md): it probes every in-scope host of every active program |
| be notified | `DISCORD_WEBHOOK_URL` or `WEBHOOK_URL` | [Changes and notifications](notifications.md) |
| scan from other addresses than yours | `RUNNER_PROVIDER=scaleway` and the `RUNNER_*` values | [Runs and runners](runs.md) |

The certificate feed is on by default. `make up` again applies a change to `.env`. The other settings,
production and backups are in [Configuration and operations](operations.md).
