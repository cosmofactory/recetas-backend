# Backend runbook

Operating recetas-backend on demo and prod. INF-6's `recetas-infra/RUNBOOK.md` links here for the backend; deploys, backups and restores live there.

Each environment is a compose project `recetas-<env>` in `/srv/recetas/<env>`, with the services `database`, `backend` and `frontend`, and `<env>` is `demo` or `prod`. Demo's stack is `recetas-infra/envs/demo/compose.yaml` (INF-2): the networks `app` (frontend and backend) and `data` (`internal: true`, backend and database only), no published ports. Prod's stack is `recetas-infra/envs/prod/compose.yaml` (INF-5), the same shape with its own networks and volume. The VM itself doesn't exist yet (INF-0). The VM scripts live in `/srv/recetas/scripts/`. Every command runs on the VM unless it starts with `ssh <vps>`.

**Who runs what.** `ssh <vps>` is the owner logging in as `admin` with the owner's unrestricted key. `/srv/recetas/*` belongs to `deploy` (`.env` is 0600), so every command runs as `deploy`: interactively `ssh <vps>`, then `sudo -iu deploy`; as a one-liner from your machine, `ssh <vps> "sudo -u deploy bash -c '<command>'"` (stdin passes through sudo, so a bundle can follow with `< bundle.json`). This repo's `demo` deploy key is restricted on the VM to `ssh-gate.sh backend demo`: it can run `deploy-service.sh demo backend sha-<7>` and nothing else, so imports, `goose` and every other command below need the owner's login.

**Always name the project and both env files.** A bare `docker compose` run in `/srv/recetas/<env>` takes the directory name (`demo`, `prod`) as the project, so it talks to a different, empty stack: an import there would go into a fresh, empty database and report success. Demo's compose file sets `name: recetas-demo` as well, but the commands here don't rely on it. Demo reads two env files: `.env` (0600; the secrets, written by recetas-infra's `Demo` workflow from its `DEMO_*` repository secrets on every run, so edits on the VM are overwritten) and `tags.env` (`BACKEND_IMAGE_TAG`, `FRONTEND_IMAGE_TAG`, written only by `deploy-service.sh`). Passing `--env-file` replaces the default `.env`, so name both; without `tags.env` the image tag is missing and compose refuses to start.

**Prod** reads `.env` (0600; written by recetas-infra's `Prod` workflow from its `PROD_*` secrets) and `versions.env` instead of `tags.env`: the same two variables, pinned in git as `recetas-infra/envs/prod/versions.env` and synced only by the `Prod` workflow (INF-5, D-INF5-1). `deploy-service.sh` refuses prod, and this repo has no prod deploy key. Never edit either file on the VM.

Set `dc` once per shell; every command below uses it:

```bash
ssh <vps>
sudo -iu deploy
cd /srv/recetas/<env>
dc="docker compose -p recetas-demo --env-file .env --env-file tags.env"        # demo
dc="docker compose -p recetas-prod --env-file .env --env-file versions.env"   # prod
$dc ps          # backend should be "Up … (healthy)"
cat tags.env    # demo: the deployed image tags (prod: cat versions.env)
```

## Deploys

A push to `main` deploys demo: after the image job pushes `sha-<7>`, CI's `deploy-demo` job runs `/srv/recetas/scripts/deploy-service.sh demo backend sha-<7>` over ssh and then checks `https://demo.asadorov.es/` and `/readyz` (see the README, Deploy). The script waits up to 180 s for the new container to turn healthy; if it doesn't, it brings the previous tag back up and the job fails. The failed container's last log lines go only to `/srv/recetas/demo/deploy.log` (the job log is public), so read them there:

```bash
tail -n 80 /srv/recetas/demo/deploy.log
```

Don't start a failed image by hand with `$dc run`: its entrypoint applies that image's migrations.

Prod never deploys from this repo's CI. A release is a recetas-infra PR that bumps `envs/prod/versions.env` to tags demo already runs (`scripts/promote.sh` there opens it), and only the owner merges it; the merge deploys prod through `deploy-env.sh`, with the same health wait and rollback (recetas-infra README.md, Releasing to prod). Its checklist asks for this repo's migrations in the range: expand/contract-safe (B3), already run on demo, `Down` tested.

## Logs

The server writes one JSON object per line to stdout. `$dc logs` keeps the last ~30 MB per service (json-file rotation, 10 MB × 3); Logfire keeps them longer, with the traces.

```bash
$dc logs --tail 200 backend
$dc logs --since 15m -f backend
$dc logs --since 1h backend | grep '"level":"ERROR"'
$dc logs --since 1h backend | grep '"status":5'        # 5xx access lines
```

What the lines are:

| `msg` | When | Fields worth reading |
|-------|------|----------------------|
| `load config failed` | boot, at ERROR, then exit 1: an env var is missing or invalid | `err` names the variable |
| `telemetry setup failed` | boot, at ERROR, then exit 1: the OTLP exporters couldn't be built | `err` |
| `starting` | boot, before the DB is touched | `version` (the image's `sha-<7>`), `app_env` |
| `telemetry disabled` | boot without `LOGFIRE_TOKEN` | |
| `server starting` | listening | `addr`, `log_level` |
| `request` | every request (a 2xx `/healthz` only at `LOG_LEVEL=debug`) | `route` (the pattern, never the raw path), `status`, `duration_ms`, `request_id`, `trace_id` |
| `catalog request failed` | a 500 from a catalog handler, at ERROR | `op`, `err` (the detail the client never sees) |
| `api handler failed` | a 500 from the API adapter (an error the handler didn't map), at ERROR | `route`, `err` |
| `panic recovered` | a handler panicked; the client got a 500, at ERROR | `panic`, `stack` |
| `health check failed` | a failing `/healthz`, at WARN | `err` |
| `server exited with error` | at ERROR: startup failed (`database: …`, `server: listen …`) or the drain didn't finish in time | `err` |
| `shutting down` / `server stopped` | SIGTERM (a redeploy or `$dc stop`) | |
| `flush telemetry failed` | shutdown couldn't send the last batch | `err` |

Lines before the JSON (`entrypoint: applying migrations`, `goose: …`, `entrypoint: launching /app/server`) come from the entrypoint on stderr.

**Following one request.** Every line of a request, the access line included, carries the same `request_id` (the server's, since the frontend doesn't send `X-Request-ID`). With telemetry on, lines also carry `trace_id`, which the frontend propagates through `traceparent`, so it joins the frontend's logs, the backend's and the SQL spans.

```bash
$dc logs backend | grep '"request_id":"<id>"'
$dc logs backend | grep '"trace_id":"<trace-id>"'
```

**Logfire.** With `LOGFIRE_TOKEN` set, traces and the same log records go to Logfire (project per INF-3, D-INF3-1). Spans are named by route (`GET /v1/dishes/{dishKey}`), with `query <Name>` children named after the sqlc query; search a `trace_id` there to see the whole request. `/healthz` makes no span.

## Health

```bash
$dc exec backend wget -qO- http://127.0.0.1:8080/healthz; echo
docker inspect --format '{{.State.Health.Status}}' "$($dc ps -q backend)"
curl -fsS https://<domain>/readyz       # from anywhere: the frontend asks /healthz for you
```

`/healthz` pings Postgres with a 1s timeout and returns `Cache-Control: no-store`:

| Response | Meaning |
|----------|---------|
| 200 `{"status":"ok"}` | The process serves and the database answers. |
| 503 `{"status":"degraded","checks":{"db":"unavailable"}}` | The ping failed: Postgres down, unreachable or refusing connections. See [Database down](#database-down). |
| 503 `{"status":"degraded","checks":{"db":"timeout"}}` | No answer within 1s: Postgres overloaded, or every pool connection busy. See [Pool exhausted](#pool-exhausted). |
| no answer | The process isn't running or is wedged: `$dc ps`, then see [Backend restart-looping](#backend-restart-looping). |

The container healthcheck (`$dc ps`) is the same request; in the repo's compose file it runs every 10s and 5 failures in a row mark the container unhealthy; demo's runs every 10s with a 3s timeout, and 3 failures in a row mark it unhealthy. The frontend's `/readyz` is 200 or 503 with no body.

## Import content

The full contract is [`content-import.md`](content-import.md). Dry run first, every time, and read the `deleted` counts and `removed` paths: anything missing from the bundle is deleted.

Removing a public path (a region, dish or variation URL, or changing its key or slug) needs an allowance (INF-7, D-INF7-3): an import that would remove a path not listed in its `--allow-removals` file exits 1, names the unlisted paths on stderr and changes nothing, in a dry run too. To allow a removal, write the paths it names, one per line without the locale (e.g. `/dishes/allioli/esp/allioli-de-codony`; a dish or region and each of its variations), to a file, mount it into the import container and pass it (see [Removals](content-import.md#removals) and the mount example under Demo and prod there). Prod's file is recetas-infra's `content/prod/allow-removals.txt`, reset by each promote PR.

`docker compose run backend` goes through the image's entrypoint, which runs `goose up` first. So even a `--dry-run` import applies any pending migrations when the compose tag is ahead of the database.

With `00011_spain_wide_variations` applied, import only with a BE-9 or later image: an older importer fails on every new variation (`position` is NOT NULL). After rolling the image back past BE-9, roll 00011 down first (it refuses while Spanish variations or `basics` dishes exist) before importing with the old image.

Run it as `deploy` from the owner's login (see "Who runs what" at the top); the repo's deploy key can't. To reseed demo with the design content, use recetas-infra's `scripts/reseed-demo.sh` (its RUNBOOK.md, Demo → Reseed). Demo's content is recetas-infra's `content/demo/bundle.json` (not this repo's design seed); recetas-infra's demo workflow reseeds it automatically with the guarded `reseed-demo.sh --auto`. Prod is never reseeded.

```bash
# From your machine; the bundle goes over stdin. Demo (under demo's deploy lock, so it never interleaves with a deploy or CI's reseed):
ssh <vps> "sudo -u deploy bash -c 'cd /srv/recetas/demo && flock -w 900 /srv/recetas/demo/.deploy.lock docker compose -p recetas-demo --env-file .env --env-file tags.env run --rm -T backend /app/import --source pipeline-<run-id> --dry-run'" < bundle.json
# Prod:
ssh <vps> "sudo -u deploy bash -c 'cd /srv/recetas/prod && docker compose -p recetas-prod --env-file .env --env-file versions.env run --rm -T backend /app/import --source pipeline-<run-id> --dry-run'" < bundle.json
echo "exit=$?"
```

If the summary is what you expect, run the same command without `--dry-run`. Then check the version and that the site serves it:

```bash
$dc exec database sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "SELECT id, source, imported_at FROM content_versions ORDER BY id DESC LIMIT 3"'
$dc exec backend wget -qSO /dev/null 'http://127.0.0.1:8080/v1/dishes?lang=en' 2>&1 | grep -i etag   # W/"<version>-en"
```

Pages pick up the new content within about a minute (the frontend's list cache and `max-age=60`).

## Roll back an image

> **Prod** runs only the tags pinned in `recetas-infra/envs/prod/versions.env` (D-INF5-1). A rollback is a `git revert` of the promotion PR there, merged by the owner and deployed by its `Prod` workflow (recetas-infra RUNBOOK.md, Prod stack → Rollback).

1. Find the previous good tag: the `<old> -> <new>` line of the deploy job's log (or `deploy.log` on the VM), `docker image ls ghcr.io/cosmofactory/recetas-backend` on the VM, or for prod the `versions.env` history in recetas-infra. Images are pulled again when they've been pruned.
2. Check the migrations between the two tags (`git diff --stat <old-sha> <new-sha> -- db/migrations` in recetas-backend; the `sha-<7>` tags are image tags, not git tags). With none, roll back the image and stop there.
3. **Demo:** re-run only the `Deploy Demo` job of the older commit's CI run (Actions → that run → the `Deploy Demo` job → Re-run this job; not "Re-run all jobs", which would rebuild and re-push the same `sha-` tag), or as the owner run `/srv/recetas/scripts/deploy-service.sh demo backend sha-<old>` on the VM (as `deploy`). Either way it's the same script, with the same health wait and rollback. **Prod:** `git revert` the promotion PR in recetas-infra and open a PR; only the owner merges it, and the merge deploys it.
4. Verify:

```bash
$dc ps backend                                                # healthy
$dc logs backend | grep '"msg":"starting"' | tail -1          # "version":"sha-<old>"
curl -fsS https://<domain>/readyz && curl -fsS https://<domain>/en/dishes/tortilla >/dev/null
```

An older image starts fine on a newer schema: its entrypoint's `goose up` finds no pending migrations (`no migrations to run. current version: N`) and leaves the newer ones in place. Every migration is expand/contract-safe against the previous release (B3), so the older binary runs on it. That's why a migration is never rolled back automatically.

## Roll back a migration

Only when the schema itself is the problem; prefer a forward fix (a new migration) in every other case.

`goose down` reverts the latest applied migration and needs its file, so it runs from an image that still contains it: the **newer** image. Stop the newer server first when the down step would break it (see the table).

> **`down` destroys data. Back up first** (prod: the INF-5 backup job, run by hand).
> - Going down past **00012** drops `dishes.photo_credit` and `variations.photo_credit`: the free-photo credits (restored by re-importing the last bundle).
> - Going down past **00011** drops `variations.slug` and `variations.position` and restores the `NOT NULL` region and the old `course` values. It refuses (and changes nothing) while a Spanish (`esp`) variation or a `basics` dish exists.
> - Going down past **00010** drops `recipe_tips` and `recipe_tip_translations`: the recipe tips (restored by re-importing the last bundle).
> - Going down past **00009** drops `variations.score`: the importance scores (restored by re-importing the last bundle).
> - Going down past **00008** drops `content_versions`: the import history and checksums.
> - Going below 00008 into **00007–00004** drops the catalog content itself.

```bash
$dc run --rm --entrypoint sh backend -c 'goose -dir /app/migrations postgres "$DATABASE_URL" status'
# After step 3 of "Roll back an image", the compose tag is the old one, so name the newer image explicitly:
BACKEND_IMAGE_TAG=sha-<new> $dc run --rm --entrypoint sh backend \
  -c 'goose -dir /app/migrations postgres "$DATABASE_URL" down'
```

`--entrypoint sh` skips the image's `goose up`, and the single quotes make `$DATABASE_URL` expand inside the container. `BACKEND_IMAGE_TAG` is the compose variable from `tags.env` (prod: `versions.env`); a variable set in the shell wins over the env files, and this one-off run doesn't change the file. Repeat `down` once per migration, newest first.

Before taking down 00008, save its rows. The dump includes the sequence position:

```bash
$dc exec -T database sh -c 'pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" --data-only -t content_versions' > content_versions-$(date -u +%F).sql
```

What each Down costs (the BE-6 migration review; every Down passes the round-trip test in `db/`):

| Migration | Down | Order and aftermath |
|-----------|------|---------------------|
| `00012_photo_credits` | **Destroys data:** drops `dishes.photo_credit` and `variations.photo_credit`, the free-photo credits. | **Roll the image back first:** today's server and importer read the columns, so dropping them under them turns every catalog request and every import into an error. With 00012 still applied, an older image serves no credits, and its importer can't import a bundle with credits (its schema rejects them) and never writes the columns, so a photo it changes keeps its old credit until the next import with a CNT-6 image. After rolling forward no photo has a credit; re-importing the last bundle (dry run first) restores them as dish and variation updates and records a new version. |
| `00011_spain_wide_variations` | **Refuses** while any Spanish (`esp`, no region) variation or `basics` dish exists, rather than drop them; otherwise drops `variations.slug` and `variations.position` (the bundle order, rebuilt from the bundle) and restores `region_id NOT NULL` and the 3-value `course` check. | **Roll the image back first** (today's server reads the columns), after importing a bundle without Spanish variations or `basics` dishes with the newer image. Until 00011 is down, the old image's importer fails on any new variation (`position` is NOT NULL), so import only after the down. Rolling forward backfills positions in region order; re-importing the last bundle (dry run first) restores the Spanish content. |
| `00010_create_recipe_tips` | **Destroys data:** drops `recipe_tips` and `recipe_tip_translations`, the recipe tips. | **Roll the image back first:** today's server and importer read the tables, so dropping them under them turns every recipe request and every import into an error. After rolling forward no recipe has tips; re-importing the last bundle (dry run first) restores them as recipe updates and records a new version. |
| `00009_add_variation_score` | **Destroys data:** drops `variations.score`, the importance scores. | **Roll the image back first:** today's server and importer read the column, so dropping it under them turns every dish and region request into a 500. After rolling forward every score is 0 and lists fall back to editorial order; re-importing the last bundle (dry run first) restores the scores as variation updates and records a new version. |
| `00008_create_content_versions` | **Destroys data:** drops `content_versions`, the import history and checksums. Back up and save the rows first. | **Roll the image back first.** Today's server reads the content version on every catalog request, so dropping the table under it turns every request into a 500. After rolling forward the table is empty: `ContentVersion` is 0 and every ETag becomes `W/"0-<locale>"`. The next import that changes content gets id 1 again and reissues ETags clients have already seen for other content (a client holding one gets a wrong 304). Re-importing the same bundle doesn't help: the catalog rows still match it, so the import prints `no changes (content version 0 is current)` and records nothing. **Restore the saved rows before any import** (below). |
| `00007_create_recipes` … `00004_create_regions` | **Destroys data:** drops the catalog tables and their content. Back up first. | Requires 00008 down first (row above). The release that needed them must be rolled back first. Rolling forward recreates empty tables. |
| `00003_create_locales` | drops `locales` (fixed reference rows, recreated by the Up) | As above. |
| `00002_drop_legacy_dishes` | recreates the empty iteration-1 `dishes` table | The one contract step (D-BE0-1). Nothing reads the legacy table; there's no reason to go below 00003. |
| `00001_create_dishes` | drops the legacy table | Never needed. |

**Roll forward** by deploying the newer image again: its entrypoint re-applies what's pending. Then, in this order:

1. **If you took down 00008**, restore its rows before any import, so the history comes back and the next version continues after the old highest id:

   ```bash
   $dc exec -T database sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -v ON_ERROR_STOP=1' < content_versions-<date>.sql
   ```

   Without the saved file, set the sequence past the old highest id (from the backup) instead: `SELECT setval('content_versions_id_seq', <old max id>)`. The history is lost, but no ETag is reissued.
2. **If you took down only 00012, 00010 and/or 00009**, re-import the last bundle (dry run first); it shows each credited dish and variation, each recipe with tips and each scored variation as updated.
3. **If you went below 00008** (00007 or lower), re-import the last bundle (on demo `testdata/content.design.json`), dry run first. It recreates the catalog and records a new version.
4. Check health and an ETag (see [Import content](#import-content)).

## Failure modes

### Backend restart-looping

- **Symptoms:** `$dc ps backend` shows `Restarting` or a climbing restart count; `/readyz` 503.
- **Check:** the last lines before each exit. `restart: unless-stopped` keeps restarting it, so look at what repeats:

```bash
$dc logs --tail 80 backend
```

| Last lines | Cause | Fix |
|------------|-------|-----|
| `entrypoint: DATABASE_URL is required` | The compose file or `.env` lost the DSN. | Fix it (demo: see [Changing configuration](#changing-configuration)). |
| `entrypoint: applying migrations`, then a `goose` error | A migration failed. goose runs each in its own transaction, so the database stays at the last good version, and the server never started. | Roll the image back (an older image starts on the current schema), then fix forward with a new migration. |
| `load config failed` with `APP_ENV "…" is invalid` or `APP_ENV is required` | `APP_ENV` isn't `local`, `demo` or `prod`. | Fix the compose file. |
| `load config failed` with `OTEL_EXPORTER_OTLP_ENDPOINT is required when LOGFIRE_TOKEN is set` (or `OTEL_EXPORTER_OTLP_ENDPOINT must be an https URL with a host`) | A token without a valid endpoint. | Set the endpoint, or blank `LOGFIRE_TOKEN`. |
| `load config failed` with `DB_MAX_CONNS "…" is invalid` (or `DB_MIN_CONNS`) | Out of range: max 1–100, min 0–max. | Fix the value or blank it for the default. |
| `telemetry setup failed` | The exporters couldn't be built from the endpoint. | Check `OTEL_EXPORTER_OTLP_ENDPOINT`. |
| `server exited with error` with `database: …` or `server: listen …` | A malformed DSN, or the port is taken. | Fix `DATABASE_URL` or `HTTP_ADDR`. |

A fix to `.env` or the compose file takes effect when the container is recreated (`$dc up -d backend`; a plain `restart` keeps the old values).

#### Changing configuration

On demo, never hand-edit `.env` or `compose.yaml` on the VM: recetas-infra's `Demo` workflow writes both on every run. Values that are secrets (`POSTGRES_*`, `LOGFIRE_TOKEN`, `OTEL_EXPORTER_OTLP_ENDPOINT`) are its `DEMO_*` repository secrets: change the secret, then run `Demo` from recetas-infra's Actions tab. Everything else (`DB_MAX_CONNS`, `DB_MIN_CONNS`, `LOG_LEVEL`, memory limits) is a recetas-infra PR to `envs/demo/compose.yaml`; demo's compose doesn't pass those today, so the server uses its defaults. The `Demo` run recreates what changed. Prod works the same way with recetas-infra's `PROD_*` secrets, `envs/prod/compose.yaml` and its `Prod` workflow (run it by hand after changing a secret); prod's image tags change only through a promotion PR.

### Database down

- **Symptoms:** `/healthz` 503 `{"db":"unavailable"}`, the container turns unhealthy, `/readyz` 503; every `/v1` request is a 500 `{"error":{"code":"internal","message":"internal error"}}`, and pages show the frontend's error page.
- **Logs:** `health check failed` at WARN and `catalog request failed` at ERROR, with `err` such as `load content version: latest content version: failed to connect to …: connection refused` (or `hostname resolving error` when the `database` container is gone).
- **Check and fix:**

```bash
$dc ps database
$dc logs --tail 100 database
df -h / /var/lib/docker                       # a full disk stops Postgres; see Disk
$dc up -d database                            # restart it if it stopped
```

The backend needs no restart: the pool reconnects on the next request, and health turns green within one check interval.

### Pool exhausted

- **Symptoms:** latency climbs for everything that needs a connection while the CPU of Postgres stays low; `/healthz` 503 `{"db":"timeout"}` (the ping waits for a connection too); after the 12s handler deadline, 500s whose `err` ends in `context deadline exceeded`. The recipe endpoint suffers first: memoised dish and region lists still need one query, the recipe needs four.
- **Check:** how many connections are open and what they do:

```bash
$dc exec database sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "SELECT state, wait_event_type, count(*), max(now() - query_start) AS longest FROM pg_stat_activity WHERE datname = current_database() GROUP BY 1, 2"'
```

  Many `active` with a long `longest`: a slow query or a lock (an import holds its advisory lock and a write transaction; let it finish). Few connections in use: the bottleneck is elsewhere.
- **Fix:** raise `DB_MAX_CONNS` (default 10, 1–100) and `DB_MIN_CONNS` (default 1); on demo through recetas-infra (see [Changing configuration](#changing-configuration)), never by editing the VM's `.env`. Ten is well above what 20 rps of millisecond reads needs, so raise it only after the check above shows the server waiting on the pool and not Postgres waiting on a lock. Each environment's Postgres allows 100 connections; leave room for an import (up to 10 more) and `psql`.

### Bad import

| Exit | What happened | Database | Next |
|------|---------------|----------|------|
| 1 | Usage error, or the bundle failed validation. stderr lists every problem as `<pointer>: <message>`. | Not contacted, nothing changed (the entrypoint's `goose up` may still have applied pending migrations). | Fix the bundle or the flags, dry-run again. |
| 1, stderr `import would remove N public path(s) not listed as allowed removals: …` | The bundle removes public paths the `--allow-removals` file doesn't list (or no file was passed). | Rolled back, nothing changed. | If the removals are intended, list exactly those paths in the file and dry-run again; otherwise fix the bundle. |
| 2 | Database error: unreachable, constraint violation or failed commit. | Rolled back, nothing changed. | Check [Database down](#database-down), then re-run the same command; an import is all-or-nothing, so a re-run is safe. |
| 0 with unexpected counts | The bundle was valid but wrong (rows missing, so deleted). | Changed: a new content version. | Re-import the previous good bundle (dry run first). Content isn't backed up separately: the pipeline's bundles are the source. |

A dry run that shows `created` for nearly everything on an environment that already holds content is pointed at the wrong project: check the `-p recetas-<env>`.

Imports take an advisory lock, so a second import waits for the first instead of interleaving. An `/schemaVersion: unsupported schemaVersion` problem means the pipeline is ahead of or behind the deployed backend; see [Schema versions](content-import.md#schema-versions).

### Telemetry export failing

Logfire unreachable or the token revoked. Requests are unaffected: export runs in background batches and never blocks a request. Logs still go to stdout as JSON. The failures show as plain-text lines on stderr from the OpenTelemetry SDK, not JSON, one per failed batch:

```
2026/10/25 12:50:19 Post "https://…/v1/logs": dial tcp …: connect: connection refused
2026/10/25 12:50:24 traces export: Post "https://…/v1/traces": dial tcp …: connect: connection refused
```

On shutdown, `flush telemetry failed` at ERROR. Batches that still fail after the exporter's own retries are dropped, so Logfire has a gap for the outage. Fix the token or `OTEL_EXPORTER_OTLP_ENDPOINT` (demo: the `DEMO_LOGFIRE_TOKEN` and `DEMO_OTEL_EXPORTER_OTLP_ENDPOINT` secrets, see [Changing configuration](#changing-configuration)). To turn telemetry off, blank `LOGFIRE_TOKEN`.

### Disk

The backend writes nothing to disk; Postgres, images and container logs do.

```bash
df -h / /var/lib/docker
docker system df
$dc exec database sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "SELECT pg_size_pretty(pg_database_size(current_database()))"'
docker image prune -af --filter "until=168h"    # the weekly prune planned in INF-5
```

`deploy-service.sh` already removes this repository's `sha-` images older than 168 h after every successful deploy, keeping the tags any env's tag file names (demo's `tags.env`, prod's `versions.env`) and this env's previous tag (recetas-infra RUNBOOK.md, Image cleanup). A full disk makes Postgres refuse writes or stop (an import exits 2, then see [Database down](#database-down)). Container logs are capped by the rotation, so the usual culprits are old images, the Postgres volume and dumps. The 80% disk alert is planned in INF-5.
