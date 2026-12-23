# Backend

This directory holds the Go code for Arium. It builds two independent programs from one module
(`github.com/fmolinar/arium/backend`):

| Program | Entry point | What it does |
|---|---|---|
| **API** | `cmd/api` | HTTP JSON API: health check, user registration/login (JWT) and profile, and the news feed. Stores users and news in MongoDB. |
| **News collector** | `cmd/collector` | Pulls DevOps/SRE/GitOps/DevSecOps/Networking news from RSS/Atom feeds and Hacker News three times a day, keeps 30 days of deduplicated articles on a volume, and syncs them into MongoDB. |

The two never call each other: the collector writes articles to its volume and syncs them into MongoDB, and the
API reads them from there.

```mermaid
flowchart LR
    browser["Browser<br/>React app"] -- "HTTPS / JSON<br/>Bearer JWT" --> api["API<br/>cmd/api"]
    api -- "users · news collections" --> mongo[("MongoDB")]

    feeds["RSS / Atom feeds<br/>13 blogs"] --> collector["News collector<br/>cmd/collector"]
    hn["Hacker News<br/>Algolia search API"] --> collector
    collector --> volume[("collector_data volume<br/>raw · articles · state · runs")]

    collector -- "sync: upsert by id,<br/>delete expired" --> mongo
```

## Software stack

| | |
|---|---|
| Language | Go 1.26+ (toolchain go1.27.2) |
| HTTP router | [chi v5](https://github.com/go-chi/chi) + [go-chi/cors](https://github.com/go-chi/cors) |
| Database | MongoDB via [mongo-driver v2](https://github.com/mongodb/mongo-go-driver) |
| Auth | [golang-jwt v5](https://github.com/golang-jwt/jwt) (HS256), passwords hashed with bcrypt (`golang.org/x/crypto`) |
| Feed parsing | [gofeed](https://github.com/mmcdole/gofeed) (RSS 2.0 and Atom) |
| Logging | `log/slog`, JSON on stdout, with the request ID (and trace/span IDs once tracing lands) on each line |
| Metrics | [OpenTelemetry](https://opentelemetry.io/docs/languages/go/) metrics SDK with the Prometheus exporter, served on a separate `/metrics` port |
| Tests | standard `testing` + `net/http/httptest`; integration tests against a real MongoDB |
| Container | multi-stage builds on `golang:1.27-alpine` → `alpine:3.22`, non-root user (see [`devops/docker`](../devops/docker)) |

## Layout

```text
backend/
├── cmd/
│   ├── api/main.go             # API entry point: config → Mongo → repositories/services/handlers → server
│   ├── admin/main.go           # Creates an admin account, or promotes an existing one
│   └── collector/
│       ├── main.go             # Collector CLI: flags, run-once or schedule mode
│       ├── config.go           # Loads and validates sources.json
│       ├── sync.go             # Syncs stored articles into MongoDB after each run
│       ├── health.go           # Heartbeat file and -healthcheck
│       ├── metrics.go          # Collector run metrics (OpenTelemetry)
│       └── sources.json        # Default feeds and Hacker News queries (embedded in the binary)
├── internal/
│   ├── config/                 # API configuration from environment variables
│   ├── database/               # MongoDB connection
│   ├── middleware/             # JWT auth, CORS, JSON access log, panic recovery, RED metrics
│   ├── logging/                # JSON slog setup; adds request and trace IDs from the context
│   ├── telemetry/              # OpenTelemetry meter provider + Prometheus /metrics listener
│   ├── server/                 # chi router, global middleware, /health, HTTP server
│   ├── user/                   # User feature: model → repository → service → handler → routes
│   ├── admin/                  # Admin overview: Grafana dashboards and Prometheus targets
│   ├── news/                   # News feed: same layering; also the Mongo import used by the collector
│   ├── forum/                  # Forum: categories, threads, flat replies, votes, news discussions
│   └── collector/              # News pipeline: collect, normalize, tag, deduplicate, store, prune, schedule
│       ├── rss/                # RSS/Atom source
│       └── hackernews/         # Hacker News source
├── pkg/response/               # Shared JSON response helpers
├── tests/integration/          # End-to-end API tests (build tag: integration)
└── migrations/                 # Reserved for data migration scripts
```

## API

### Endpoints

| Method | Path | Auth | Description |
|---|---|---|---|
| `GET` | `/health` | – | `200 {"status":"healthy"}` if MongoDB answers a ping within 2s, else `503` |
| `GET` | `/api/v1/users/config` | – | `{turnstileSiteKey?}` for the sign-up and password pages |
| `POST` | `/api/v1/users/register` | – | Create a user (`name`, `email`, `password`, `turnstileToken`), email a verification link, and return `{token, user}`. `400` if Turnstile rejects it, `503` if Cloudflare can't be reached |
| `POST` | `/api/v1/users/login` | – | Check credentials and return `{token, user}` |
| `POST` | `/api/v1/users/verify-email` | – | Redeem a verification link's `token`; returns the user, now `emailVerified` |
| `POST` | `/api/v1/users/me/verification` | Bearer JWT | Email a new verification link (burst 3, then 1/min). `409` if already verified |
| `POST` | `/api/v1/users/forgot-password` | – | `email`, `turnstileToken`. Emails a reset link if the address has an account; `202` either way |
| `POST` | `/api/v1/users/reset-password` | – | `token`, `password`. Sets the password, marks the email verified, and returns `{token, user}` |
| `GET` | `/api/v1/users/me` | Bearer JWT | Current user's profile |
| `PATCH` | `/api/v1/users/me` | Bearer JWT | Update the current user's `name` |
| `GET` | `/api/v1/admin/overview` | Bearer JWT, admin | `{grafana?: {url, dashboards, error?}, prometheus?: {url, targets, error?}}`, read from `GRAFANA_URL` / `PROMETHEUS_URL`. A tool is absent when unconfigured, and `error` is set when it's unreachable |
| `GET` | `/api/v1/news` | – | News, newest first: `{items, nextCursor}`. Query: `tag` (`devops`/`sre`/`gitops`/`devsecops`/`networking`), `limit` (1–100, default 20), `cursor` (a previous `nextCursor`) |
| `GET` | `/api/v1/forum/categories` | – | `{items: [{slug, threadCount, lastActivityAt?}]}`: `general`, then one per news topic. News discussions of untagged articles go to `general` |
| `GET` | `/api/v1/forum/threads` | optional | `{pinned?, items, nextCursor}`. Query: `category`, `sort` (`active` default, `new`, `top`), `limit`, `cursor`. Pinned threads come on the first page only |
| `GET` | `/api/v1/forum/threads/{id}` | optional | One thread; a deleted one is a placeholder |
| `GET` | `/api/v1/forum/threads/{id}/replies` | optional | `{items, nextCursor}`, oldest first |
| `GET` | `/api/v1/forum/articles/{articleID}` | optional | `{article, thread}` for a news article; `thread` is `null` until the first reply |
| `POST` | `/api/v1/forum/threads` | Bearer JWT | Create a thread (`category`, `title` 5–120 chars, `body` ≤10,000 chars of Markdown) |
| `POST` | `/api/v1/forum/threads/{id}/replies` | Bearer JWT | Reply (`body`). `409` if the thread is locked |
| `POST` | `/api/v1/forum/articles/{articleID}/replies` | Bearer JWT | Reply to a news article, starting its thread: `{thread, reply}` |
| `PATCH` | `/api/v1/forum/threads/{id}`, `/api/v1/forum/replies/{id}` | Bearer JWT, author | Edit within 15 minutes of posting |
| `DELETE` | `/api/v1/forum/threads/{id}`, `/api/v1/forum/replies/{id}` | Bearer JWT, author or admin | Erase the text and author, leaving a placeholder |
| `PUT`/`DELETE` | `/api/v1/forum/threads/{id}/vote`, `/api/v1/forum/replies/{id}/vote` | Bearer JWT | Upvote or withdraw: `{score, voted}`. Not on your own posts |
| `PATCH` | `/api/v1/forum/threads/{id}/moderation` | Bearer JWT, admin | Set `pinned` and/or `locked` |

Creating threads and replies, and voting, also need a confirmed email address (`403` until then).
"optional" means the token is read if present (to fill in each post's `voted`) and ignored if missing or invalid.
Errors are always `{"error": "<message>"}` with a matching status code.

### How a request flows

`cmd/api/main.go` wires everything by hand (no DI framework). Each feature is layered the same way:
**routes → handler → service → repository → MongoDB**.

```mermaid
flowchart TB
    req["HTTP request"] --> mw["Global middleware<br/>request ID · real IP · JSON access log · RED metrics · panic recovery · 30s timeout · CORS"]
    mw --> router{"chi router"}
    router -- "/health" --> health["server.health<br/>pings MongoDB"]
    router -- "/api/v1/users/*" --> routes["user.Routes"]

    routes -- "register, login" --> handler["user.Handler<br/>decode JSON, validate, map errors to status codes"]
    routes -- "me" --> auth["middleware.Auth<br/>verify Bearer JWT, put user ID + role in context"]
    auth -- "valid token" --> handler
    auth -- "missing / invalid" --> r401["401"]

    handler --> service["user.Service<br/>bcrypt hashing, credential checks, issue JWT"]
    service --> repo["user.Repository<br/>queries, unique email index"]
    repo --> mongo[("MongoDB<br/>users collection")]

    handler --> resp["pkg/response<br/>JSON body + status"]
```

What happens on login, and on a later authenticated call:

```mermaid
sequenceDiagram
    autonumber
    participant C as Client
    participant H as user.Handler
    participant S as user.Service
    participant R as user.Repository
    participant M as MongoDB
    participant A as middleware.Auth

    C->>H: POST /api/v1/users/login {email, password}
    H->>S: Login(email, password)
    S->>R: FindByEmail(email)
    R->>M: find one in users
    M-->>R: user document
    S->>S: bcrypt compare, sign HS256 JWT (sub = user ID, role, 24h expiry)
    H-->>C: 200 {token, user}

    C->>A: GET /api/v1/users/me, Authorization: Bearer token
    A->>A: verify signature and expiry, put user ID in context
    A->>H: Me()
    H->>S: Profile(user ID)
    S->>R: FindByID
    R->>M: find one by _id
    H-->>C: 200 {user}
```

### Design notes

- **Auth uses JWT, not sessions.** The API stays stateless: tokens are HS256 with a 24-hour expiry and carry the
  user ID (`sub`) and a `role` claim. `middleware.Auth` is applied per route group, not globally.
- **Sign-up** emails a link to confirm the address; `user.emailVerified` records it. Links carry a random 256-bit
  token; only its SHA-256 is stored, in `user_tokens` with a TTL index, and each works once. A new link revokes
  the previous one; verification links last 24 hours, reset links 1 hour. Email goes out after the response
  (`internal/email`: Resend, or the log when `RESEND_API_KEY` is unset), so neither timing nor answers reveal
  whether an address has an account. Turnstile (`internal/turnstile`) accepts an answer only for the form it was solved on (action `signup` or
  `password_reset`) and only from `TURNSTILE_HOSTNAMES`, and fails closed: if Cloudflare can't be
  reached, sign-up answers 503 rather than skipping the check. A password reset doesn't revoke JWTs already
  issued, which stay valid until they expire (24 hours).
- **Admins** are made only with `cmd/admin` (`go run ./cmd/admin -email ... -name ...`, or
  `docker compose exec -it backend ./admin ...`), which needs direct database access; registration always
  creates `user`s. Admin routes need the token's `admin` role (`middleware.RequireRole`) and re-read the role
  from MongoDB, so a demotion takes effect immediately rather than when the token expires.
- **The forum** (`internal/forum`) stores `forum_threads`, `forum_replies` and `forum_votes`. Authors are a
  `{id, name}` snapshot taken when posting. Replies are flat. Each thread keeps `reply_count`, `score` and
  `last_activity_at` on itself so lists need no joins; a vote is a document with a unique `(target_id, user_id)`
  index, inserted or deleted, then the target's `score` is incremented. Those pairs of writes aren't
  transactional, so a crash between them can leave a count off by one. A news discussion is a thread with an
  `article` snapshot (unique index on `article.id`) and no author or body, created by its first reply, so it
  outlives the article's expiry from the feed. Posting is limited to a burst of 5 then 5 a minute per user
  (`middleware.RateLimitUser`), and other writes to 60 a minute. The frontend renders bodies as Markdown with
  raw HTML and images off.
- **The API never proxies Grafana or Prometheus.** Admins open them at their own hostnames behind Cloudflare
  Access (see [`devops/docker/README.md`](../devops/docker/README.md#grafana-and-prometheus-from-the-internet));
  the API only reads the dashboard list and scrape targets over the internal network.
- **Configuration comes only from environment variables** (`internal/config`) and is passed down explicitly
  rather than read from globals. `JWT_SECRET` is required, and the API refuses to start without it.
- **Graceful shutdown:** on SIGINT/SIGTERM, in-flight requests get up to 10 seconds to finish, then the Mongo
  connection is closed.
- **Adding a feature:** create `internal/<feature>/` with the same model/repository/service/handler/routes split
  and mount it in `server.go`.

### Configuration

| Variable | Default | |
|---|---|---|
| `JWT_SECRET` | **required** | HMAC key for signing tokens (`openssl rand -base64 32`) |
| `ADDRESS` | `:8080` | Listen address |
| `FRONTEND_URL` | `http://localhost:3000` | Origin allowed by CORS |
| `MONGO_URI` | `mongodb://localhost:27017/arium` | MongoDB connection string |
| `MONGO_DB` | `arium` | Database name |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` |
| `METRICS_ADDRESS` | empty = off | Serve Prometheus metrics at `/metrics` on this address, e.g. `:9464` (`:9464` in Compose) |
| `GRAFANA_URL` | empty = off | Where the admin overview reads dashboards, e.g. `http://grafana:3000` (anonymous viewer access) |
| `PROMETHEUS_URL` | empty = off | Where the admin overview reads scrape targets, e.g. `http://prometheus:9090` |
| `TURNSTILE_SITE_KEY`, `TURNSTILE_SECRET_KEY` | empty = off | Cloudflare Turnstile on sign-up and password reset |
| `TURNSTILE_HOSTNAMES` | `FRONTEND_URL`'s host | Comma-separated sites a Turnstile answer may come from |
| `RESEND_API_KEY` | empty = log emails | Resend API key for verification and reset email |
| `EMAIL_FROM` | `arium <no-reply@goarium.com>` | Sender address, on a domain verified in Resend |
| `GRAFANA_PUBLIC_URL`, `PROMETHEUS_PUBLIC_URL` | empty = no links | Public addresses the admin page links to, e.g. `https://grafana.goarium.com` |

### Logs and metrics

Both programs log one JSON object per line to stdout through `log/slog`, tagged with `service` (`arium-api` or
`arium-collector`). The API's access log has one `"msg":"request"` line per request with `method`, `path`,
`route` (the chi pattern), `status`, `bytes`, `duration_ms`, `remote_ip`, `user_agent` and `request_id`. The
request ID is also returned in the `X-Request-Id` header, and any line logged with the request's context carries
it. Panics are logged as one JSON line with the stack trace and answered with a 500.

Metrics use the OpenTelemetry SDK and are exported in the Prometheus format on their own listener, so `/metrics`
isn't reachable through the API port. Along with Go runtime and process metrics:

| Metric | Labels | |
|---|---|---|
| `http_server_request_duration_seconds` (histogram) | `http_request_method`, `http_route`, `http_response_status_code` | API request duration; its `_count` gives rate and errors |
| `http_server_active_requests` | `http_request_method` | API requests in flight |
| `db_client_operation_duration_seconds` (histogram) | `db_operation_name`, `db_collection_name`, ... | Duration of the API's MongoDB commands (otelmongo) |
| `forum_posts_total` | `type` (`thread`, `reply`) | Forum posts created |
| `forum_votes_total` | `action` (`add`, `remove`) | Forum votes cast or withdrawn |
| `collector_runs_total` | `result` (`success`, `failure`) | Collector runs |
| `collector_run_duration_seconds` (histogram) | `result` | Run duration, including storage and the MongoDB sync |
| `collector_articles_written_total` | | New articles stored |
| `collector_articles_duplicates_total` | `match` (`url`, `title`) | Articles skipped as already stored |
| `collector_last_run_articles` | | New articles stored by the last run |
| `collector_source_articles_total` | `source` | Articles fetched per source, before deduplication |
| `collector_source_failures_total` | `source` | Failed fetches per source |
| `collector_last_success_timestamp_seconds` | | Unix time of the last successful run |

`http_route` is the chi route pattern (`/api/v1/news`, `/api/v1/users/me`), or `unmatched` for a 404 that matched
no route, so labels stay low-cardinality. Collector metrics can only be scraped while the scheduler is running.
Prometheus and the Grafana dashboards that read these metrics are in [`devops/observability`](../devops/observability).

The API also records traces when `OTEL_EXPORTER_OTLP_ENDPOINT` is set (`http://tempo:4318` in Compose), sending
them over OTLP/HTTP; the other standard `OTEL_*` exporter and sampler variables apply too. Each request gets a
server span named after its route (`GET /api/v1/news/{id}`), with a client span for every MongoDB command under it.
Command bodies aren't recorded, since they hold user data. The span's `client.address` is the `CF-Connecting-IP`
address the logs use, not `X-Forwarded-For`. The API is treated as a public endpoint: a client's `traceparent`
starts a new trace linked to it, rather than continuing it. `middleware.Tracing` sits outside `Logging`, so the
access log line and anything else logged with the request's context carry `trace_id` and `span_id`.

## News collector

The collector is a standalone program. By default it runs once and exits. With `-schedule` (which is how it
runs in Docker) it stays up and collects at fixed times every day.

### Data flow

```mermaid
flowchart TB
    sched["Scheduler<br/>00:00 · 08:00 · 16:00 UTC"] --> collect

    subgraph collect ["Collect: all sources concurrently, 15s timeout each, panics isolated"]
        direction LR
        rss["rss.Source ×9<br/>RSS / Atom"]
        hn["hackernews.Source<br/>13 keyword queries, at least 20 points"]
    end

    collect -- "raw payload + parsed articles" --> normalize["Normalize<br/>canonical URL → ID = sha256 prefix<br/>strip HTML, truncate, UTC times"]
    normalize -- "missing title or bad URL" --> rejected(["rejected"])
    normalize --> age{"older than 7 days?"}
    age -- "yes" --> stale(["stale"])
    age -- "no" --> dedupRun["Dedup within the run<br/>by ID; first source wins"]
    dedupRun --> tag["Tagger<br/>keyword rules → devops · sre · gitops · devsecops · networking"]

    tag --> persist

    subgraph persist ["Persist: holds state/.lock"]
        direction TB
        rawCheck{"raw payload identical<br/>to last one stored?"}
        rawCheck -- "no" --> writeRaw["write raw/source/date/runID.xml|json"]
        rawCheck -- "yes" --> skipRaw(["skip"])
        seenCheck{"URL in seen.json or<br/>title in titles.json?"}
        seenCheck -- "no" --> writeArticles["append to articles/date/runID.ndjson<br/>record URL + title"]
        seenCheck -- "yes" --> dup(["duplicate, not saved"])
        prune["Prune data older than 30 days<br/>day dirs, manifests, state entries"]
        manifest["write runs/runID.json<br/>counts, duplicates, errors, pruned"]
        writeArticles --> prune
        dup --> prune
        prune --> manifest
    end

    persist --> volume[("collector_data volume")]
```

### What's on the volume

```text
/data
├── raw/<source>/<YYYY-MM-DD>/<runID>.xml|json   # upstream response, verbatim, only when it changed
├── articles/<YYYY-MM-DD>/<runID>.ndjson         # one normalized article per line, new in this run
├── runs/<runID>.json                            # manifest, written last: its presence means the run finished
└── state/
    ├── seen.json                                # article ID → first seen
    ├── titles.json                              # normalized title → first seen
    ├── raw.json                                 # source → sha256 of last stored payload
    └── .lock                                    # flock held while a run writes
```

Each article uses the same JSON shape as the frontend's news items:

```json
{"id":"9986f806dbfc29e0","title":"…","summary":"…","source":"openssf.org","url":"https://…",
 "tags":["devsecops"],"publishedAt":"2026-09-24T19:32:24Z","fetchedAt":"…","origin":"openssf-blog"}
```

### Run policy

- **Schedule:** 3 times a day, every day (`COLLECTOR_SCHEDULE`, `COLLECTOR_TIMEZONE`). Runs missed while the
  collector is down are not made up, and a failed run doesn't stop the schedule. With `-run-on-start`
  (`COLLECTOR_RUN_ON_START`, on in Docker Compose) it also runs once at startup, so a fresh deploy has news
  without waiting for the next scheduled time.
- **Duplicates are never saved.** An article is skipped if its canonical URL or its normalized title was already
  stored; titles under 4 words are compared by URL only. Raw payloads identical to the last one stored are
  skipped.
- **Retention:** 30 days (`COLLECTOR_RETENTION`). `-since` must be ≤ `-retention` so pruned articles can't come
  back.
- **Failures:** a failed source is recorded in the manifest and the others carry on. A one-off run exits
  non-zero only if *every* source fails.
- **Health:** before each wait the scheduler writes the next run time to a heartbeat file. `-healthcheck` fails
  if that run is more than 10 minutes overdue, meaning the loop died or a run is hung.
- **MongoDB sync:** after each run, every article on the volume fetched within the retention window is upserted
  into the `news` collection by `id`, and older ones are deleted. Re-importing everything keeps the sync
  idempotent and lets a run that couldn't reach MongoDB be caught up by the next one; a failed sync fails the run.
- **Concurrency:** a lock file stops a manual `-once` run and the scheduled run from writing at the same time.
- **Delivery is at-least-once:** a crash between writing articles and saving state can repeat some articles in
  the next run, so consumers should deduplicate by `id`.

### Flags

| Flag | Env var | Default | |
|---|---|---|---|
| `-out` | `COLLECTOR_OUT_DIR` | `./data` | Output directory |
| `-sources` | `COLLECTOR_SOURCES` | built-in `sources.json` | Custom feeds / Hacker News queries |
| `-schedule` | `COLLECTOR_SCHEDULE` | empty = run once | Daily run times, `HH:MM,HH:MM,...` |
| `-timezone` | `COLLECTOR_TIMEZONE` | `UTC` | Time zone for `-schedule` |
| `-run-on-start` | `COLLECTOR_RUN_ON_START` | `false` | With `-schedule`, also run once at startup |
| `-retention` | `COLLECTOR_RETENTION` | `720h` | Delete stored data older than this; `0` keeps everything |
| `-since` | `COLLECTOR_SINCE` | `168h` | Ignore articles older than this |
| `-timeout` | `COLLECTOR_SOURCE_TIMEOUT` | `15s` | Per-source timeout |
| `-health-file` | `COLLECTOR_HEALTH_FILE` | `$TMPDIR/collector-heartbeat.json` | Heartbeat written in schedule mode |
| `-healthcheck` | | | Exit non-zero if the next scheduled run is overdue |
| `-mongo-uri` | `MONGO_URI` | empty = no sync | Sync stored articles into this MongoDB after each run |
| `-mongo-db` | `MONGO_DB` | `arium` | Database for `-mongo-uri` |
| `-metrics-address` | `COLLECTOR_METRICS_ADDRESS` | empty = off | Serve Prometheus metrics at `/metrics` on this address |
| | `LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` |
| `-once` | | | Run once even if a schedule is set |
| `-dry-run` | | | Print articles as NDJSON, write nothing |

## Running and testing

```sh
cd backend

# API
cp .env.example .env                 # set JWT_SECRET
go run ./cmd/api

# Collector
go run ./cmd/collector -dry-run      # fetch live sources and print, write nothing
go run ./cmd/collector               # run once, write to ./data (gitignored)
go run ./cmd/collector -schedule 00:00,08:00,16:00

# Checks (the same ones CI runs)
gofmt -l .                           # must print nothing
go vet ./...
go test ./...                        # unit tests; no network or Docker needed

# Integration tests: the real HTTP server against MongoDB, in a throwaway database
docker run -d --rm -p 27017:27017 mongo:latest
go test -tags=integration ./tests/integration/...   # TEST_MONGO_URI overrides the address
```

To run the whole stack, API and collector included, in Docker, see [`devops/docker`](../devops/docker).
