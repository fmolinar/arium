# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project overview

Arium is a portfolio project showcasing frontend, backend, SRE, and DevOps skills. It has two independently
versioned apps in one repo — a Go API (`backend/`) and a React app (`arium/`) — deployed together via Docker
Compose (`devops/docker/`).

## Commands

### Backend (`backend/`, Go 1.26+, toolchain pinned to go1.27.2)

```sh
cd backend
cp .env.example .env          # set JWT_SECRET at minimum
go run ./cmd/api               # run the API locally

go build ./...
go vet ./...
gofmt -l .                     # CI fails if this outputs anything

go test ./...                                          # unit tests (integration tests are skipped)
go test ./... -run TestName                             # single unit test
go test -tags=integration ./tests/integration/...        # integration tests, needs a reachable MongoDB

go run ./cmd/admin -email you@example.com -name "Name"   # create or promote an admin (prompts for a password)
go run ./cmd/seed -reset                                 # drop the local database and fill it with mock data

go run ./cmd/collector -dry-run                          # news collector: fetch live sources, print NDJSON only
go run ./cmd/collector                                   # run once, write to ./data (gitignored)
go run ./cmd/collector -schedule 00:00,08:00,16:00       # stay up, run daily at those times (-timezone, -once)
```

In Docker the `collector` service starts with the stack, runs once at startup and then on `COLLECTOR_SCHEDULE`
(default 3×/day UTC), writing to the `collector_data` volume. Its healthcheck (`collector -healthcheck`) reads a heartbeat file the
scheduler writes before each wait and fails once a run is more than 10 minutes overdue. One-off run:
`cd devops/docker && docker compose run --rm collector -once`.

Integration tests are gated behind the `integration` build tag so contributors without Docker aren't blocked
by `go test ./...`. To run them, start Mongo first:

```sh
docker run -d --rm -p 27017:27017 mongo:latest
```

### Frontend (`arium/`, React 19 + Vite)

```sh
cd arium
npm run dev        # dev server
npm run build       # production build
npm run lint         # eslint
npm run preview       # preview a production build
```

### Full stack (Docker Compose)

```sh
cd devops/docker
cp .env.example .env   # set JWT_SECRET
docker compose up -d --build
```

Runs `app` (React, host port 3000 → container 4173), `backend` (Go API, 127.0.0.1:8080), `mongo` (127.0.0.1:27017, no auth),
`collector`, `prometheus` (127.0.0.1:9090), `alertmanager` (127.0.0.1:9093), `loki`, `tempo` (plus a one-shot
`tempo-init` that chowns its volume), `alloy`, `docker-socket-proxy` and `grafana` (127.0.0.1:3001, anonymous viewers;
edit as user `admin`, password `GRAFANA_ADMIN_PASSWORD`, default `admin`). From the internet Grafana and Prometheus are
reached at their own hostnames on the Cloudflare Tunnel behind Cloudflare Access
(`GRAFANA_PUBLIC_URL`/`PROMETHEUS_PUBLIC_URL`; setup in `devops/docker/README.md`), never through the app. Make a site
admin with `docker compose exec -it backend ./admin -email ...`. `JWT_SECRET` is required — compose refuses to start the backend without it.

## Architecture

### Backend request flow

`cmd/api/main.go` wires everything by hand (no DI framework): loads config → connects Mongo → for each feature
constructs `Repository` (and calls `EnsureIndexes`) → `Service` → `Handler` → passes the handlers into `server.New`. `server.go` builds
the chi router, mounts global middleware (logging, recoverer, timeout, CORS), and mounts feature routers under
`/api/v1/...`.

Each feature (`user`, `news`, `forum`) follows a fixed layering, all under `internal/<feature>/`:

- `model.go` — domain type plus request/response DTOs
- `repository.go` — MongoDB access
- `service.go` — business logic (registration, login, profile updates)
- `handler.go` — HTTP handlers, translates between DTOs and service calls
- `routes.go` — mounts the feature's chi sub-router, applies `middleware.Auth` to protected routes only

`admin` (`internal/admin/`) has no repository: its service queries Grafana and Prometheus over HTTP, and it
reads roles through `user.Service`.

New backend features should follow this same model/repository/service/handler/routes split and be mounted from
`server.go` the same way `user` is.

### Legal pages

`/terms` and `/privacy` (`arium/src/pages/Terms.jsx`, `Privacy.jsx`, shared layout `components/LegalPage.jsx`) are
linked from the footer; the operator, contact URL and effective date live in `arium/src/legal/config.js`. The
Privacy Policy states facts about the stack: no analytics, no cookies, Turnstile only on sign-up/reset pages, Resend for account email, self-hosted fonts, `localStorage` only for theme/bookmarks/sign-in session, request logs and traces with IP/user agent, account fields, public forum posts (name shown, email never; delete erases text and name), Cloudflare and Atlas as processors, 14-day log
and trace retention (Loki `retention_period`, Tempo `block_retention`) and 30-day metrics (`PROMETHEUS_RETENTION`). Change it, and bump `EFFECTIVE_DATE`, when any of those change.

### Auth

JWT (HS256) issued by `middleware.NewToken` on login/register, carrying the user ID as `Subject` and a `Role`
custom claim. `/users/register`, `/login`, `/verify-email`, `/forgot-password` and `/reset-password` are rate limited per
client IP (`middleware.RateLimit`, 10/min, burst 10), all `/users` routes cap bodies at 16 KiB and send `Cache-Control: no-store`, and requests are validated
in `user/model.go` (emails trimmed and lowercased, password 8–72 bytes). `middleware.Auth(cfg)` is applied per-route-group (see `user.Routes`), not globally — validates
the bearer token and injects the user ID/role into the request context, readable via `middleware.UserID(ctx)` /
`middleware.UserRole(ctx)`.

### Sign-up, email verification and password reset

`/register`, `/verify-email`, `/forgot-password` and `/reset-password` (`arium/src/pages/`). Register and the
reset request carry a Cloudflare Turnstile answer (`components/auth/Turnstile.jsx`, site key from
`GET /api/v1/users/config`); `internal/turnstile` verifies it, checks the `action` (`signup`/`password_reset`, the
same names the frontend renders) and the `hostname` (`TURNSTILE_HOSTNAMES`, default `FRONTEND_URL`'s host), and
fails closed (503). `internal/email` sends
through Resend, or logs the message (link included) when `RESEND_API_KEY` is unset. One-time tokens live hashed
in `user_tokens` (TTL index; `user.TokenStore`), single-use, newest-only; verify 24h, reset 1h. Mail is sent in a
goroutine after the response so forgot-password can't reveal which addresses have accounts, and it always
answers 202. `emailVerified` is on the user; admins (`EnsureAdmin`/`SetRole`) and password resets set it.
`Layout` shows a resend banner to unverified users. Integration tests swap in a capturing mailbox and a fake
Turnstile (`tests/integration/signup_test.go`), and `request()` sends a per-test `CF-Connecting-IP` so the
`/users` rate limit doesn't leak between tests. The CSP in `arium/vite.config.js` allows
`challenges.cloudflare.com` for Turnstile.

### Admin and ops console

Admins exist only via `cmd/admin` (`user.Service.EnsureAdmin`); registration always assigns `RoleUser`, so the
role can't be claimed by registering an email first. The frontend keeps `{token, user}` in `localStorage`
(`arium/src/auth/`), shows `LOGIN`/`SIGN UP` or `[ ADMIN ]`/`LOGOUT` in `Layout`, and `/admin` (`pages/Admin.jsx`) polls
`GET /api/v1/admin/overview` (`middleware.RequireRole(admin)` plus a role re-read from Mongo). The API reads
Grafana's `/api/search` (anonymous Viewer) and Prometheus' `/api/v1/targets` at `GRAFANA_URL`/`PROMETHEUS_URL` on
the compose network, so new provisioned dashboards appear without frontend changes, and returns links built
from `GRAFANA_PUBLIC_URL`/`PROMETHEUS_PUBLIC_URL`. Those hostnames are routed by the Cloudflare Tunnel and
protected by Cloudflare Access, which is the only authentication in front of either tool; the API deliberately
doesn't proxy them. The same variables set Grafana's `GF_SERVER_ROOT_URL` and Prometheus' `--web.external-url`.

### Forum

`internal/forum` (collections `forum_threads`, `forum_replies`, `forum_votes`) serves `/api/v1/forum`. Reads are
public behind `middleware.OptionalAuth` (a valid token fills in each post's `voted`; a bad one is ignored);
writes need `middleware.Auth` and are limited per user by `middleware.RateLimitUser`, and posting and voting
also need `emailVerified` (checked in `Service.author`, 403 `ErrUnverified`; the frontend's `SignInPrompt` says
so). Categories are `general` (forum-only, for threads that fit no topic, and for untagged articles' discussions)
followed by `news.Topics`; the frontend's list is `CATEGORIES` in `api/forum.js`. Replies are flat. Thread lists page with a cursor that encodes the sort (`active`/`new`/`top`), so
a cursor from one sort is rejected by another; pinned threads come separately on the first page. A news
discussion is a thread with an `article` snapshot and no author, created by `ReplyToArticle` on the first reply
(unique index on `article.id`), so it outlives the article's 30-day expiry. Authors edit for `EditWindow`
(15 min); delete (author or admin) erases body and author in Mongo, leaving a placeholder. Admin checks
(delete, `PATCH .../moderation`) re-read the role through `user.Service.Profile`. The service clock is
truncated to milliseconds to match what Mongo stores. Frontend: `pages/Forum*.jsx`, `components/forum/`,
`api/forum.js`; Markdown via `react-markdown` (no raw HTML, no images), lazy-loaded. The Terms and Privacy
pages describe the forum's rules and data; keep them in step with it.

### Config

`internal/config.Load()` reads env vars once at startup (`ADDRESS`, `FRONTEND_URL`, `MONGO_URI`, `MONGO_DB`,
`JWT_SECRET`, `METRICS_ADDRESS`, `GRAFANA_URL`, `PROMETHEUS_URL`, `GRAFANA_PUBLIC_URL`, `PROMETHEUS_PUBLIC_URL`,
`TURNSTILE_SITE_KEY`, `TURNSTILE_SECRET_KEY`, `RESEND_API_KEY`, `EMAIL_FROM`) and exits if `JWT_SECRET` is unset. `Config` is passed explicitly through the
call chain rather than accessed as a global.

### Logging and metrics

- `internal/logging.Setup(service)` (first line of both `main`s) installs a JSON `slog` logger on stdout as the
  default, at `LOG_LEVEL` (default info). That also routes the stdlib `log` package through it. Its handler adds
  `request_id` (chi) and `trace_id`/`span_id` (OTel span in the context) to any record logged with a context, so
  use `slog.InfoContext(r.Context(), ...)` in request code. `logging.Fatal` replaces `log.Fatal`.
- `middleware.Logging` = chi `RequestID` + `realIP` + one `"msg":"request"` access line per request (route is the
  chi pattern); it also sets `X-Request-Id`. `realIP` trusts only `CF-Connecting-IP` (Cloudflare overwrites it), never
  `X-Forwarded-For`/`X-Real-IP`/`True-Client-IP`, which clients can forge; don't swap in chi's `RealIP`. `middleware.Recoverer` replaces chi's, logging the panic as one JSON line.
- `internal/telemetry.NewMetrics(service)` builds the OTel meter provider with the Prometheus exporter (its own
  registry plus Go/process collectors). `Serve(ctx, addr)` exposes `/metrics` on a separate listener (`METRICS_ADDRESS`
  for the API, `-metrics-address`/`COLLECTOR_METRICS_ADDRESS` for the collector; empty disables; `:9464` in Compose).
- `middleware.Metrics(meter)` records `http.server.request.duration` (semconv buckets; method, `http.route`, status)
  and `http.server.active_requests`; it sits outside `Recoverer` so panics count as 500s. Unmatched routes get
  `http.route="unmatched"` to bound cardinality. `server.New` takes the meter; tests pass a noop one.
- Forum metrics: `forum.posts{type}` and `forum.votes{action}` (`forum_posts_total`, `forum_votes_total`).
- Collector metrics live in `cmd/collector/metrics.go` (`collector.runs{result}`, `collector.run.duration`,
  `collector.articles.written`/`.duplicates{match}`, `collector.source.articles`/`.failures{source}`, and gauges
  `collector.last_success.timestamp` and `collector.last_run.articles`). Counters start at 0 so `increase()` sees
  them, but a run that ends before the first scrape (usually the startup run) is still missed; the gauges cover it.
- Prometheus names come out with unit suffixes: `http_server_request_duration_seconds`, `collector_runs_total`,
  `collector_last_success_timestamp_seconds`. Dashboards in `devops/observability/grafana/dashboards/*.json` use
  those names and the datasource uids `prometheus` and `loki`.
- Tracing: `telemetry.NewTracing` exports OTLP/HTTP when `OTEL_EXPORTER_OTLP_ENDPOINT` is set (`http://tempo:4318`
  in Compose), otherwise its `Provider()` is a noop. `middleware.Tracing` (otelhttp) is mounted first, outside
  `Logging`, so access lines carry `trace_id`; it renames the span to `METHOD route` after routing, overwrites
  `client.address` with the `CF-Connecting-IP` value (otelhttp reads `X-Forwarded-For`), records no HTTP metrics
  (noop meter; `Metrics` does that), and treats the API as a public endpoint (client `traceparent` → link, not
  parent). `database.Connect` takes the tracer provider for otelmongo spans (command bodies off); otelmongo also
  emits `db_client_operation_duration_seconds` through the global meter provider. otelmongo has no tagged releases
  for driver v2, so it's pinned to the pseudo-version of the contrib release commit matching `otelhttp`.
  `server.New` and `database.Connect` take a tracer provider; tests pass `trace/noop`.
- Logs: Alloy ships `arium-*` containers' stdout (except PR previews' `arium-pr-*` and CI's `arium-ci-*`) to Loki through `docker-socket-proxy` (read-only container
  and network endpoints; without `NETWORKS=1` discovery fails and no logs ship; on the internal `docker_api` network), labelled `container`, `compose_service` and `level`, with
  `trace_id` as structured metadata. Grafana's Loki and Tempo datasources link logs and traces both ways.
- SLOs and alerts: `devops/observability/prometheus/rules/slo.rules.yml` (availability 99.5% non-5xx, latency 99%
  ≤ 500 ms, both over 30 days; multiwindow burn-rate alerts with a 20-request minimum, plus `APIDown`,
  `CollectorDown`, `CollectorStale`, `CollectorNeverSucceeded`), unit-tested by `rules/tests/slo_test.yml`, which
  matches labels and annotations exactly. Alertmanager has no notification integration yet.

### News collector

`cmd/collector` is a standalone CLI (separate from the API) that ingests DevOps/SRE/GitOps/DevSecOps/Networking news and
writes it to a directory, meant to be a Docker volume. With `-mongo-uri` (env `MONGO_URI`, set in Compose) each run
then syncs the stored articles into Mongo's `news` collection, which the API serves from `GET /api/v1/news`.

- Sources live in `internal/collector/<source>/`: `rss` (RSS/Atom feeds via gofeed) and `hackernews` (Algolia
  HN Search, title keyword queries with typo tolerance off (else "bgp" matches "GPU") run at most 4 at a time, ≥20 points, only stories newer than `-since`). The default source list is
  `cmd/collector/sources.json`, embedded with `go:embed`; `-sources` points at a replacement. Each flag also has a
  `COLLECTOR_*` env var. A feed's `tags` apply to all its items; `categories` keeps only items with a matching
  `<category>`, for mixed vendor newsrooms (Cisco, and HPE's for Juniper, whose newsroom redirects there). Nokia's
  newsroom has no feed of its own releases, and its site answers 403 to the collector's User-Agent.
- `Collector.Collect` runs every `Source` concurrently, each with its own timeout and with panics recovered, then:
  `Normalize` (canonical URL, ID = first 16 hex chars of sha256(URL), plain-text title/summary, UTC) → drop
  articles older than `MaxAge` → deduplicate across sources → `Tagger.Tag` → `Persist`.
- `Persist` holds `Store.Lock` (a flock on `state/.lock`; `ErrLocked` if taken), writes raw payloads unless the
  sha256 matches the source's last stored one (`state/raw.json`), writes articles whose ID isn't in
  `state/seen.json` and whose `TitleKey` isn't in `state/titles.json`, runs `Store.Prune(retention)`, then writes
  the manifest.
- Retention (`-retention`, default 30 days) deletes day directories, manifests and state entries older than the
  cutoff. `-since` must be ≤ `-retention`, which the CLI enforces; otherwise pruned dedup state would let old
  articles back in. `TitleKey` returns "" for titles under 4 words, so generic titles are deduplicated by URL only.
- On-disk layout: `raw/<source>/<date>/<runID>.<ext>`, `articles/<date>/<runID>.ndjson`, `state/*.json`,
  `runs/<runID>.json` (the manifest, written last). Writes are atomic (temp file + rename), and source names and
  run IDs must pass `collector.ValidName`.
- Schedule mode (`-schedule`) is a loop around `Schedule.Next`, with no cron in the image. Missed runs aren't made
  up, and a failed run is logged without stopping the loop.
- A failed source is recorded in the manifest and the run continues. The CLI exits non-zero only when every
  source fails (`ErrAllSourcesFailed`), so a scheduler alerts on outages but not on one flaky feed.
- Delivery is at-least-once across crashes, so consumers should deduplicate by `id`.
- The Mongo sync (`cmd/collector/sync.go`) re-imports every article on the volume fetched within `-retention`,
  not just the run's new ones, via `news.Service.Import`: an upsert by `id` (the Mongo `_id`), then a delete of
  articles fetched before the cutoff. That makes it idempotent and lets a run that couldn't reach Mongo be caught up
  by the next. A sync failure fails the run. The `news` package owns the Mongo schema (snake_case bson, camelCase
  JSON); `cmd/collector` converts `collector.Article` to `news.Article`, so `internal/collector` never imports Mongo.
- `GET /api/v1/news?tag=&limit=&cursor=` is public, newest first, and pages with an opaque `nextCursor` over
  (`published_at`, `_id`) so ties on publish time don't skip or repeat articles.
- `collector.Article` uses the same JSON field names as the frontend news items, and tags are the slugs
  `devops|sre|gitops|devsecops|networking` (`TOPICS` in `arium/src/api/news.js`).
- The frontend calls the API at relative `/api` URLs. `vite` and `vite preview` proxy them to `API_PROXY_TARGET`
  (default `http://localhost:8080`; `http://backend:8080` in Compose), so there's no API URL in the build.
  `NewsHub` pages through `useNews` (server-side tag filter, `nextCursor`), and `NewsTicker` fetches the 5 newest.
- In Compose the collector also runs once at startup (`COLLECTOR_RUN_ON_START=true`, flag `-run-on-start`), so a
  fresh stack gets news without waiting for the next slot. It writes a heartbeat due now before that run, so the
  healthcheck gives it the usual 10-minute grace.
- Hacker News is lower-volume than the RSS feeds (a dry run on 2026-10-26 found 19 stories in the 7-day window). Its
  queries used to run one at a time and timed out on Lambda on almost every run from Oct 12 to Oct 26, 2026, so
  its scarcity in Mongo before then was an outage, not low volume.
- On Lambda, CloudWatch alarms cover failed runs and a source failing for 3 runs in a row (SNS topic, optional
  `alarm_email`); see `devops/terraform/README.md`.
- On AWS Lambda (`devops/terraform/`, see its README) the same binary detects `AWS_LAMBDA_RUNTIME_API` and runs
  one collection per invocation (EventBridge Scheduler) in Mongo-only mode: no file store, `news.Service.Ingest`
  inserts articles whose `_id` and `title_key` aren't stored yet (never overwriting, so `fetched_at` stays first-seen)
  and deletes expired ones. The URI comes from `MONGO_URI` or the SSM SecureString named by `MONGO_URI_PARAMETER`.
  Build with `devops/terraform/build.sh`. `aws-lambda-go` is at v1.54.0 (v1.55+ needs Go 1.26, which go.mod now requires).
- With `COLLECTOR_ARCHIVE_BUCKET` set, the Lambda also copies each run's raw payloads and manifest to S3
  (`cmd/collector/archive.go`) under the file store's keys (`collector.RawKey`/`ManifestKey`). It's best-effort: a
  failed write is logged, never fails the run, and happens even when the Mongo insert failed.
- Terraform: `devops/terraform/bootstrap/` (applied once by hand, local state) owns the state bucket
  (`arium-tfstate-<account>`), the archive bucket, the `arium-collector-boundary` permissions boundary and the
  GitHub OIDC role's inline policy. The collector stack (`devops/terraform/`) keeps state in that bucket
  (`-backend-config=bucket=...`, `use_lockfile`) and derives the bucket and boundary names from the same prefix.
  Every IAM role it creates must carry the boundary, or CI can't create it.
- To show the Lambda's data, the Compose backend reads `${MONGO_URI}` (the `MONGO_URI` GitHub secret in the deploy
  job; unset falls back to the local `mongo`). The Compose collector always syncs to the local `mongo`, so its
  upserting `Import` never shares a collection with the Lambda's `Ingest`.
- Collector tests never touch the network: they use `httptest.Server` with `testdata/` fixtures, and `t.TempDir()`
  for storage.

### CI/CD

`.github/workflows/collector.yaml` is manual (`workflow_dispatch`: plan, apply or destroy of `devops/terraform`) on
GitHub-hosted runners, in the `aws` environment, with AWS credentials from OIDC (`vars.AWS_ROLE_ARN`,
`vars.AWS_REGION`, `vars.TF_STATE_BUCKET`, `secrets.TF_VAR_MONGO_URI`). After an apply it invokes the function once
and fails if that run fails.

`.github/workflows/deploy-local.yaml` runs on push to `main` (self-hosted runner): `test` job (the reusable
`test.yaml`) spins up Mongo, runs `gofmt`, `go vet`, `go build`, unit tests, and integration tests against it; `deploy`
job (gated on `test` passing) rebuilds, runs `devops/docker/check-configs.sh` (`promtool` config check and alert rule
tests, Alertmanager, Loki and Alloy configs), redeploys the Docker Compose stack in place, then reloads the configs, which are bind-mounted, so
compose doesn't recreate containers on a config-only change: `SIGHUP` to Prometheus once `/-/ready` answers (a SIGHUP
during startup kills it, and as a manual stop that skips `restart: unless-stopped`), Alertmanager and Alloy, and a
restart of Loki, Tempo and Grafana. There is no separate frontend CI job yet.

`.github/workflows/preview.yaml` runs on every PR from a branch of this repo (forks are skipped): the same `test.yaml`,
then deploys the PR (merged into its base) as its own Compose project `arium-pr-<n>` from
`devops/docker/compose.preview.yaml` (app, backend, mongo only; images `arium-preview-*:pr-<n>`), published on all
interfaces at port `4000 + n` so LAN browsers open `http://<mac>.local:<port>`. It uses mock data only and never
connects to production: each deploy runs the `seed` service (`backend/cmd/seed`, built into the backend image), which
drops the preview's own mongo and refills it through the feature services (`internal/seed`: accounts `*@arium.test`
with password `preview-password`, articles linking to example.com, forum threads/replies/votes, a pinned post and a
news discussion). `cmd/seed` needs `-reset` and refuses `mongodb+srv://` URIs. `TestSeed` (integration) keeps the
mock data in step with the schema; when a feature adds a collection or field, add it to `internal/seed` too. No email
is sent, no Turnstile, no collector or observability, and `JWT_SECRET` is `PREVIEW_JWT_SECRET` (`preview`
environment; else random per deploy), never production's. It also runs `check-configs.sh` under its own project.
Closing the PR removes the stack, its volume and images. Never give a preview a production URI.

`main` requires a code-owner review; the owner merges
with `gh pr merge --admin` (use `gh api -X PATCH repos/fmolinar/arium/pulls/<n> -f base=main` to retarget a PR,
since `gh pr edit` fails on a classic-Projects GraphQL error). Both jobs run on the `mac-server` runner (a Mac
with Docker Desktop), which serves `goarium.com` through a Cloudflare Tunnel shared with another project and run outside this stack,
routed to host port 3000 (repo variable `PUBLIC_HOSTNAME`). The Compose `cloudflared` service (profile `tunnel`)
needs a tunnel of its own; never give it a shared tunnel's token. On `mac-server` it runs Arium's own tunnel, which
routes `grafana.goarium.com` and `prometheus.goarium.com` (behind Cloudflare Access) to `grafana:3000` and
`prometheus:9090`; CI enables the profile only when the `CLOUDFLARE_TUNNEL_TOKEN` secret is set. `vite preview` only answers hosts in
`ALLOWED_HOSTS`. If that runner is offline, runs sit queued, and a newer push cancels the queued one. As a launchd
service the runner can't unlock the Keychain, so each job first runs `.github/scripts/docker-config-no-keychain.sh`,
which points `DOCKER_CONFIG` at a config whose `credsStore` is a stub that never has credentials (with no
`credsStore` at all, the macOS CLI falls back to `osxkeychain`).

## Next steps

Decisions already made (don't re-litigate): MongoDB stays the store for news (already deployed, document-shaped
data, a few thousand docs at most; no Postgres/Elasticsearch). Observability uses OpenTelemetry with the Grafana
stack, not ELK (Elasticsearch is too heavy for the Docker Desktop host, and ELK is log-centric).

Done: **structured logging**, **metrics + Grafana**, **logs in Loki** (via Alloy), **traces in Tempo** (API and
MongoDB) and **SLOs with burn-rate alerting** (Prometheus rules → Alertmanager), all as separate services rather
than `grafana/otel-lgtm`.

Observability follow-ups: an Alertmanager notification integration, browser tracing (traces start at the API), a
black-box probe of the public URL, Tempo's metrics generator, and replacing the collector's heartbeat-file
healthcheck with `collector_last_success_timestamp_seconds`.

Also open: frontend lint in CI (previews only build it), a post-deploy `/health` check in the deploy job, the planned
`devops/jenkins/` work, and the rest of `devops/kubernetes/` (only the collector `CronJob` exists; see its README).
