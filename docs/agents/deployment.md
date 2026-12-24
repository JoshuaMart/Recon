---
description: The Compose files, the image, the isolation check, CI and the backup script.
---

# Deployment

What is in `deploy/compose`, `.github/workflows` and the `Makefile`. How to run and update it is in the
[guide](../guide/operations.md).

## The two Compose files

They are two complete files, not a base and an override: **a change to a service goes in both**. CI only
checks that each one parses.

| Different on purpose | Local | Production |
|---|---|---|
| Entry | ports on `127.0.0.1`, for Recon and certstream | no port. Traefik joins Recon on an external network |
| `public_url` | `RECON_PUBLIC_URL` | built from `RECON_HOST`, so the route and the origin cannot differ |
| `host.docker.internal` | mapped | not mapped: a ScopesExtractor on the same host needs another address |
| Render concurrency | the default | halved, a shared VPS drops captures above |
| certstream | free | `cpus`, `GOMAXPROCS` to the same value, and a low `cpu_shares` |
| Capabilities of `recon` | the default ones | none |
| Stop | 10 seconds, Docker's default | 45 seconds for Recon, 1 minute for PostgreSQL |
| Images of the browsers and their relay | fixed | `CHROME_IMAGE`, `SOCAT_IMAGE` |

Same on purpose: the networks `control`, `scan` and `browser`, and the project name `recon`, so both use the
same volumes on one host.

### Adding a setting

Neither stack mounts a configuration file or passes `.env` as a whole. A setting reaches the binary only if
its `RECON_*` line is in the `environment` of `recon`. For one that the owner should set:

1. in `internal/config`, the field and its default (`config.go`), with a `secret` tag if it is one, and its
   validation (`validate.go`)
2. `config.example.yml` (tested)
3. both Compose files, and `.env.example`
4. `groups` in `web/src/lib/config.ts`

- Use `${X:-default}`, or `${X:?message}` when required. `CT_URL` has no colon (`${CT_URL-...}`): unset is the
  stack's feed, set and empty turns it off.
- An empty variable still overrides the default. Pass one only for a setting that accepts being empty.
- Only a list of texts can come from a variable, separated by commas (`RECON_RENDER__BROWSERS`):
  `RECON_DISCOVERY__PORTS=80,443` fails the start.
- An unknown key, in the file or in the environment, does not stop the start. `Loaded.Page` (`origin.go`) gives its
  name to the settings page, never its value: it may be a secret under a misspelled name.

## The image

`deploy/compose/Dockerfile`, built from the repository root: the interface, then the binary with the
interface in it, then a distroless image running as uid 65532.

- **No shell and no curl.** The probe is `recon healthcheck`, which calls `localhost:8080`: another
  `http.addr` needs its `-url`.
- `/data/screenshots` is created with the runtime user's ownership, which a named volume takes on first use.
  A bind mount there would not be writable.
- `up --build` does not pull. The browsers and FastRecon follow a moving tag, so they stay
  at the version first pulled until `docker compose pull`.
- No image is published: production builds from its checkout.
- **The Fingerprinter is a private module.** `deploy/download-modules.sh` reads it with a deploy key, in the image and
  in CI. The Dockerfile mounts the key as a build secret, for that step only.

## Order of start

```mermaid
flowchart LR
  PG[postgres healthy] --> R[recon] & B[backup]
```

- `recon` does not wait for the browsers, FastRecon or certstream: each loop retries. A browser recreated is
  found again, by the relay at its next connection and by Recon with it.
- `certstream.yml` and `backup.sh` are mounted, not built. A change to one does not
  recreate its container: restart the service.

## Isolation

| Network | On it | Internet |
|---|---|---|
| `control` | PostgreSQL, the backup, Recon | none (`internal: true`) |
| `scan` | Recon, FastRecon, certstream, the relay `cdp` | yes |
| `browser` | the browsers, the relay `cdp` | yes |
| `traefik`, production | Recon | Traefik's |

Two properties matter: PostgreSQL is reached by Recon and the backup only, and the browsers, which run code
from targets, reach neither. A service added to `control` breaks the first, one added to `browser` weakens the
second.

- **Recon drives the browsers and is not on their network.** Docker lets both ends of a network open
  connections, so on `browser` a page could call Recon. `cdp` only relays from `scan` to the browsers: one port per
  browser, since a DevTools address is only valid on the browser that gave it.
- **Recon sends requests to targets, and reaches PostgreSQL.** They go through `probeClient`
  (`internal/fingerprint/probes.go`), which refuses any address on a network Recon is attached to: see
  [Rendering](rendering.md#pitfalls).

`verify-isolation.sh` probes the running stack from inside the containers. **Each "cannot reach" sits next to
a probe that must succeed**, so that a missing tool does not pass for isolation: keep that when adding one. It
probes `chrome-1` only, and does not check that FastRecon and certstream cannot reach PostgreSQL. It must run
from the repository root, and is not part of CI.

## Backups

`backup.sh` runs in the image of the database, so that `pg_dump` matches the server: change both versions
together. One script serves the nightly loop, the Makefile and the integration tests.

| Choice | Why |
|---|---|
| `pipefail` | a `pg_restore` that dies halfway hands `psql` a script without `COMMIT`: it rolls back and exits 0 |
| the schema is dropped and the dump replayed in one transaction | a failed restore changes nothing |
| no `pg_restore --clean` | it trips over the constraints that partitions inherit |
| written as `.part`, then renamed | a dump cut short is not taken for a good one |
| `verify` reads the schema version and the `instance` row | an empty restore would otherwise pass |

- **In `loop`, `once` is the condition of an `if`, where the shell ignores `set -e`.** Each step of `once`
  therefore checks its own failure and returns. Keep that when adding one.
- The Makefile targets act on the stack of `RECON_COMPOSE`, the local one by default. `prod-%` runs any of them
  on the production one: `make prod-backup`. They find the dumps in the container, wherever the host keeps them.
- `make restore` stops Recon first, and leaves it stopped if the restore fails.

## CI

| Job | Checks | In `make check` |
|---|---|---|
| `lint` | `go vet` and golangci-lint, both with the integration tag | yes |
| `sqlc` | generated code is up to date, queries are valid | yes |
| `test` | unit tests, with the race detector | yes |
| `integration` | the same with `-tags integration`, on real PostgreSQL containers | `make test-integration` |
| `image` | the image builds, both Compose files parse | no |
| `web` | types, tests, then a build | all but the build |
| `docs` | the site builds | `pnpm run docs:build` |
| `secrets` | gitleaks on the whole history | the pre-commit hook, on what is staged |

- **Go modules are never cached in CI** (`.github/actions/go-modules`, `skip-cache` for the linter). The repository is
  public: a pull request from a fork can read the caches of `main`, and they would hold the source of the
  Fingerprinter. An artifact, a pushed image or `pull_request_target` would leak it, or its key, as well.
- The action deletes the key before the next step runs. A new job that builds Go code uses it, not `setup-go`.
- No job is filtered by path: a required check that does not run stays pending forever.
- The versions of golangci-lint and sqlc are pinned in `ci.yml` only. Go's is in `go.mod`, `ci.yml` and the
  Dockerfile.
- The hook needs `git config core.hooksPath .githooks`. Without Docker it lets the commit through, with a
  message.
- `DOCKER_HOST` is set by the Makefile from the Docker context, since testcontainers does not read it. A plain
  `go test -tags integration` may need it.

## Tests

| Guarded | By |
|---|---|
| a failed nightly dump keeps the good ones, a dump restores over damaged data, a truncated one changes nothing, a file that is not a dump is refused | `internal/store/store_integration_test.go` |
| the example file equals the defaults, it lists every setting and so does the settings page, no secret is shown | `internal/config/config_test.go` |
| the source of a value, the names ignored, their values kept out | `internal/config/origin_test.go` |
| each wrong value is refused with the name of its setting, the runner's settings together | `internal/config/validate_test.go` |

Not covered: the pruning of old dumps, the isolation in CI, and that the two Compose files
agree with each other and with `.env.example`.
