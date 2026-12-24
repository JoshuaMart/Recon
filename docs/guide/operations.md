---
description: Where each setting lives, the two stacks, networks, backups, GeoIP files and updates.
---

# Configuration and operations

## Where a setting lives

| In the configuration | In the interface |
|---|---|
| public URL, API key, database | programs, manual programs, local rules |
| the services around Recon and their keys | auto-scan per program, the certificate feed per wildcard |
| ports, cadences, concurrency, thresholds | triage, tags, notes |
| the auto-scan default | saved searches and their alerts |
| notification channels | |

The configuration is read once, at startup, in this order, the last one winning:

```mermaid
flowchart LR
  D[defaults] --> F[YAML file<br/>-config] --> E["RECON_* variables"]
```

- `config.example.yml` lists every setting with its default.
- A variable is `RECON_` and the path in capitals, two underscores between levels: `verification.batch` is
  `RECON_VERIFICATION__BATCH`. `render.browsers` takes its addresses separated by commas; the other lists, such as
  `discovery.ports`, are set in the file only.
- A wrong value stops the start, with every problem listed. A misspelled name does not, and leaves the default
  in place: **Settings** lists the names it ignored, and what differs from the defaults.

The two Docker stacks use no file: they pass the common settings from `.env`, whose names are shorter
(`.env.example` explains each). For any other setting, add its `RECON_*` line under `environment` of the
`recon` service. Then run `make up`, or `make prod-up`: restarting the container does not read `.env` again.
For a setting that only a file holds, mount one in the service and start it with `serve -config` and its path.

| Changing | Also |
|---|---|
| `RECON_API_KEY` | ends every session, and the tokens of the remote jobs in flight |
| `RECON_PORT` | set `RECON_PUBLIC_URL` to match, or the interface can read but not write |
| `POSTGRES_PASSWORD` | is only read when the database is created. Later, change it in PostgreSQL too |

## The two stacks

| | Local, `compose.yaml` | Production, `compose.prod.yaml` |
|---|---|---|
| Start | `make up` | the command below |
| Entry | `127.0.0.1:8080` | your Traefik, which must already run on the host. No port is published |
| Public URL | `RECON_PUBLIC_URL` | `https://` and `RECON_HOST` |
| Verification | off, `VERIFICATION_ENABLED` | the same |
| Renders at once | 20 | 10, `RENDER_CONCURRENCY` |
| Certificate feed | takes the cores it wants | at most `CERTSTREAM_CPUS`, 4 |
| Backups | `var/backups` | `BACKUP_DIR`, an absolute path outside the checkout |
| Logs | not capped, the browsers' discarded | capped |

In production, set `RECON_HOST` and `BACKUP_DIR` in `.env`, and `TRAEFIK_NETWORK`, `TRAEFIK_ENTRYPOINT` or
`TRAEFIK_CERTRESOLVER` if yours differ from the defaults. Then, from the repository root:

```sh
prod() { docker compose --env-file .env -f deploy/compose/compose.prod.yaml "$@"; }
prod up -d --build --wait
```

With `make` on the host, `make prod-up` does the same, and every target for the stack has its `prod-` twin.

Run one stack per host: both have the same project name, so the same volumes.

## The Fingerprinter key

The Fingerprinter is private and Recon is public. The build reads it with a deploy key: read-only, for that one
repository, and revoked in its settings without touching anything else.

```sh
ssh-keygen -t ed25519 -N '' -C recon-build -f var/fingerprinter.key
gh repo deploy-key add var/fingerprinter.key.pub -R JoshuaMart/Fingerprinter -t recon-build
gh secret set FINGERPRINTER_DEPLOY_KEY -R JoshuaMart/Recon < var/fingerprinter.key
```

| Where | The key is |
|---|---|
| `make up` | `var/fingerprinter.key`, which git ignores, or the path in `FINGERPRINTER_KEY_FILE` |
| production | the same. Give the server a key of its own, to revoke it alone |
| CI | the secret `FINGERPRINTER_DEPLOY_KEY`, which a pull request from a fork does not get: its Go jobs fail |

Never publish the image or the binary: they hold the detections of the Fingerprinter as they are written.

## Networks

```mermaid
flowchart LR
  T[Traefik<br/>production only] --> R
  subgraph control[control, no internet]
    PG[(PostgreSQL)]
    BK[backup]
  end
  subgraph scan
    R[Recon]
    FR[FastRecon]
    CS[certstream]
    CDP[relay]
  end
  subgraph browser
    CH[3 browsers]
  end
  R --- PG
  BK --- PG
  R --> FR & CS & CDP
  CDP --> CH
```

The browsers run code written by targets, so they reach neither Recon nor the database: Recon opens its
connections to them through a relay, which lets none through the other way. `make
verify-isolation` checks it on the running local stack, `make prod-verify-isolation` in production.

## Backups

The database is dumped every day at `BACKUP_HOUR` (3, in UTC) and kept
`BACKUP_RETENTION_DAYS` (14). Screenshots are not in it: they stay in their own volume, and the next renders
take new ones. A dump that fails is said in the log of the `backup` service, tried again
every minute until the hour ends, and never replaces a good one.

| To | Local | Production |
|---|---|---|
| dump now | `make backup` | `make prod-backup` |
| check the latest dump, in a scratch database | `make restore-check` | `make prod-restore-check` |
| restore over the live database | `make restore FILE=recon-….dump` | `make prod-restore FILE=recon-….dump` |

A restore that fails leaves the database as it was, and Recon stopped: start it again. Check a dump from time to time: it is
the only proof that it can be restored.

## GeoIP files

Network owner and country come from two MaxMind files, `GeoLite2-ASN.mmdb` and `GeoLite2-City.mmdb` (or
`GeoLite2-Country.mmdb`), in `var/geoip`, or `GEOIP_DIR` in production. Without them these fields stay
empty. Recon neither downloads nor refreshes them: replace the files, then restart Recon.

## Updating

```sh
make backup
git pull
docker compose --env-file .env -f deploy/compose/compose.yaml pull
make up
```

The `pull` matters: without it, the images of FastRecon and the browsers stay at the
version first downloaded. Migrations run when Recon starts. In production, the same with `prod`.

Under the hood: [Deployment](../agents/deployment.md).
