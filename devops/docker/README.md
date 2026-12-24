# Docker (`devops/docker/`)

This directory has the Dockerfiles and the Compose file that run the whole Arium stack on one machine. CI deploys
the stack from here (see [`devops/`](..)), and you can run the same stack locally.

## Services

```mermaid
flowchart LR
    user["Browser"] -- ":3000" --> app["app<br/>arium-react<br/>vite preview :4173"]
    app -- "proxy /api" --> backend["backend<br/>arium-backend<br/>Go API :8080"]
    backend -- "mongodb://mongo:27017" --> mongo[("mongo<br/>arium-mongo")]
    mongo --- mongoVol[("volume: mongo_data")]

    internet["RSS feeds + Hacker News"] -- "HTTPS" --> collector["collector<br/>arium-collector<br/>3 runs/day"]
    collector --- colVol[("volume: collector_data")]
    collector -- "sync news" --> mongo

    prometheus["prometheus<br/>arium-prometheus"] -- "scrape :9464/metrics" --> backend
    prometheus -- "scrape :9464/metrics" --> collector
    prometheus -- "alerts" --> alertmanager["alertmanager<br/>arium-alertmanager"]
    backend -- "OTLP spans :4318" --> tempo["tempo<br/>arium-tempo"]
    proxy["docker-socket-proxy<br/>read-only Docker API"] -- "container logs" --> alloy["alloy<br/>arium-alloy"]
    alloy -- "push" --> loki["loki<br/>arium-loki"]
    grafana["grafana<br/>arium-grafana"] -- "PromQL" --> prometheus
    grafana -- "LogQL" --> loki
    grafana -- "TraceQL" --> tempo
    grafana --> alertmanager
    user -- "127.0.0.1:3001" --> grafana

    subgraph net ["network: arium_network"]
        app
        backend
        mongo
        collector
        prometheus
        alertmanager
        loki
        tempo
        alloy
        grafana
    end
```

`docker-socket-proxy` sits on a second, internal network (`docker_api`) shared only with `alloy`, and `tempo-init`
(not shown) runs once before `tempo` to make its volume writable.

| Service | Image (Dockerfile) | Ports (host → container) | Storage | Restart |
|---|---|---|---|---|
| `app` | `arium-react` ([`Dockerfile`](Dockerfile)) | 3000 → 4173 | – | unless-stopped |
| `backend` | `arium-backend` ([`Dockerfile.backend`](Dockerfile.backend)) | 127.0.0.1:8080 → 8080 | – | unless-stopped |
| `mongo` | `mongo:latest` | 127.0.0.1:27017 → 27017 | `mongo_data` → `/data/db` | unless-stopped |
| `collector` | `arium-collector` ([`Dockerfile.collector`](Dockerfile.collector)) | none | `collector_data` → `/data` | unless-stopped |
| `prometheus` | `prom/prometheus:v3.15.0` | 127.0.0.1:9090 → 9090 | `prometheus_data` → `/prometheus` | unless-stopped |
| `grafana` | `grafana/grafana:13.2.3` | 127.0.0.1:3001 → 3000 | `grafana_data` → `/var/lib/grafana` | unless-stopped |
| `alertmanager` | `prom/alertmanager:v0.34.2` | 127.0.0.1:9093 → 9093 | `alertmanager_data` → `/alertmanager` | unless-stopped |
| `loki` | `grafana/loki:3.7.9` | none | `loki_data` → `/loki` | unless-stopped |
| `tempo` | `grafana/tempo:2.10.10` | none | `tempo_data` → `/var/tempo` | unless-stopped |
| `tempo-init` | `grafana/tempo:2.10.10` | none | `tempo_data` → `/var/tempo` | runs once |
| `alloy` | `grafana/alloy:v1.21.1` | none | `alloy_data` → `/var/lib/alloy/data` | unless-stopped |
| `docker-socket-proxy` | `tecnativa/docker-socket-proxy:v0.5.0` | none | `/var/run/docker.sock` (read-only) | unless-stopped |

The browser calls the API at relative `/api` URLs on port 3000, and `vite preview` in the `app` container
proxies them to `backend` (`API_PROXY_TARGET=http://backend:8080`), so those requests are same-origin. The API's
port 8080 is published on 127.0.0.1 only, for direct local calls, and its CORS policy allows `FRONTEND_URL` (`http://localhost:3000`). The collector fetches
sources over HTTPS and, after each run, syncs articles into Mongo's `news` collection over `arium_network`. Its healthcheck runs `collector -healthcheck` every minute
and marks the container unhealthy once a scheduled run is more than 10 minutes overdue.

The backend and collector serve Prometheus metrics on port 9464, which is reachable only on `arium_network`.
Prometheus scrapes them every 15s, and Grafana reads Prometheus. Their configuration, datasource and dashboards
are mounted read-only from [`devops/observability`](../observability). Both publish their ports on 127.0.0.1 only.

The backend sends a trace of every request to Tempo, and Alloy ships the stdout of every `arium-*` container to
Loki. Alloy reaches Docker only through `docker-socket-proxy`, which allows read-only requests about containers
(list, inspect, logs) and networks, and refuses everything else. Alloy finds no containers if networks are refused. Prometheus evaluates the SLO and availability rules and sends alerts to
Alertmanager. Loki and Tempo keep 14 days, Prometheus 30 (see the Privacy Policy before changing either).

## Images

| Dockerfile | Build | Runtime |
|---|---|---|
| `Dockerfile` | `node:22-alpine`: `npm ci`, `npm run build` | same image, serves `dist/` with `vite preview --host 0.0.0.0` |
| `Dockerfile.backend` | `golang:1.27-alpine`: static `CGO_ENABLED=0` binary | `alpine:3.22`, CA certificates, non-root `app` user |
| `Dockerfile.collector` | `golang:1.27-alpine`: static binary with embedded tzdata | `alpine:3.22`, CA certificates, non-root `app` user, `/data` pre-created and owned by `app` so a fresh volume is writable |

All builds use the repository root as the build context. `.dockerignore` keeps out `node_modules`, build output,
`.env` files and local collector data.

## Configuration

Compose reads `devops/docker/.env`, which is gitignored. Copy [`.env.example`](.env.example) to get started.

| Variable | Used by | Default | |
|---|---|---|---|
| `JWT_SECRET` | backend | **required**: compose won't start without it | `openssl rand -base64 32` |
| `MONGO_URI` | backend | `mongodb://mongo:27017/arium` | Set to the Atlas connection string to serve what the Lambda collector writes. The `collector` service always syncs to the local `mongo` |
| `MONGO_DB` | backend | `arium` | Database name |
| `COLLECTOR_SCHEDULE` | collector | `00:00,08:00,16:00` | Daily run times |
| `COLLECTOR_TIMEZONE` | collector | `UTC` | e.g. `America/Los_Angeles` |
| `COLLECTOR_RUN_ON_START` | collector | `true` | Also collect once when the container starts |
| `COLLECTOR_RETENTION` | collector | `720h` | Keep 30 days of data |
| `COLLECTOR_SINCE` | collector | `168h` | Ignore articles older than 7 days (must be ≤ retention) |
| `COLLECTOR_SOURCE_TIMEOUT` | collector | `15s` | Per-source timeout |
| `LOG_LEVEL` | backend, collector | `info` | `debug`, `info`, `warn` or `error` |
| `GRAFANA_ADMIN_PASSWORD` | grafana | `admin` | Password for the `admin` user. Applied when `grafana_data` is first created |
| `PROMETHEUS_RETENTION` | prometheus | `30d` | How long Prometheus keeps metrics. The SLOs are measured over 30 days |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | backend | `http://tempo:4318` | Where the API sends traces. Set it empty to turn tracing off |
| `GRAFANA_PUBLIC_URL` | grafana, backend | `http://localhost:3001` | Where browsers open Grafana: its root URL and the admin page's links. See [below](#grafana-and-prometheus-from-the-internet) |
| `PROMETHEUS_PUBLIC_URL` | prometheus, backend | `http://localhost:9090` | Where browsers open Prometheus: its external URL and the admin page's links |
| `TURNSTILE_SITE_KEY`, `TURNSTILE_SECRET_KEY` | backend | – | Cloudflare Turnstile on sign-up and password reset. Unset = no bot check. See [below](#sign-up-email-and-bot-check) |
| `RESEND_API_KEY` | backend | – | Sends verification and password-reset email through Resend. Unset = emails are written to the backend log instead |
| `EMAIL_FROM` | backend | `arium <no-reply@goarium.com>` | Sender, on a domain verified in Resend |
| `COMPOSE_PROFILES` | compose | – | `tunnel` starts the `cloudflared` service |
| `CLOUDFLARE_TUNNEL_TOKEN` | cloudflared | – | Token of a tunnel used only by this stack |

The backend's `ADDRESS` and `FRONTEND_URL` are set in `compose.yaml` itself. In CI the deploy job takes `JWT_SECRET`,
`MONGO_URI`, `GRAFANA_ADMIN_PASSWORD`, `CLOUDFLARE_TUNNEL_TOKEN`, `TURNSTILE_SECRET_KEY` and `RESEND_API_KEY` from
the GitHub secrets of the same names, and `GRAFANA_PUBLIC_URL`, `PROMETHEUS_PUBLIC_URL`, `TURNSTILE_SITE_KEY` and
`EMAIL_FROM` from the repo variables. It turns on the `tunnel` profile only when the token secret is set.

## Commands

```sh
cd devops/docker
cp .env.example .env                        # then set JWT_SECRET

docker compose up -d --build                # build and start everything
docker compose ps
docker compose logs -f backend              # or app / mongo / collector
docker compose down                         # stop; volumes are kept
docker compose down -v                      # stop and DELETE all volumes (Mongo, collector, metrics, logs, traces, Grafana)

# Collector
docker compose logs -f collector            # runs, and the next scheduled time
docker compose run --rm collector -once     # collect right now, alongside the scheduler
docker run --rm -v docker_collector_data:/data alpine ls -R /data   # browse the volume

# Site admin: sees dashboards and scrape targets at http://localhost:3000/admin
docker compose exec -it backend ./admin -email you@example.com -name "Your Name"   # create or promote

# Observability
open http://localhost:3001                  # Grafana (admin / GRAFANA_ADMIN_PASSWORD): Arium folder
open http://localhost:9090/targets          # Prometheus scrape targets: all should be UP
open http://localhost:9090/alerts           # alert rules and their state
open http://localhost:9093                  # Alertmanager: firing alerts and silences
# Grafana → Explore: Loki ({compose_service="backend"}) and Tempo (search by service arium-api)
docker compose logs backend | jq 'select(.msg == "request")'   # logs are JSON lines
```

Volume names get the Compose project name as a prefix (by default `docker`, the directory name), which is why the
collector volume appears as `docker_collector_data`.

## Grafana and Prometheus from the internet

Both stay bound to 127.0.0.1. To open them from elsewhere, publish them as their own hostnames on the Cloudflare
Tunnel and put a [Cloudflare Access](https://developers.cloudflare.com/cloudflare-one/applications/configure-apps/self-hosted-apps/)
policy in front, so Cloudflare checks who you are before any request reaches the Mac. Nothing in this repo
authenticates them: Prometheus has no login at all, and Grafana lets anonymous visitors view dashboards (so the
API can list them for the admin page, and so you don't sign in twice). **Create the Access application before the
tunnel route**, or the dashboards are public for as long as they're unprotected.

In the Cloudflare dashboard (Zero Trust):

1. **Access → Applications → Add → Self-hosted.** Add both hostnames, e.g. `grafana.goarium.com` and
   `prometheus.goarium.com`, with a policy that allows only your identity (Action *Allow*, Include *Emails* →
   your address, or a GitHub login method restricted to your account). Keep the session short, e.g. 24h.
2. **Networks → Tunnels → (a tunnel of this stack's own) → Public hostnames → Add**: `http://grafana:3000` and
   `http://prometheus:9090`, reached over the compose network by the `cloudflared` service (profile `tunnel`,
   `CLOUDFLARE_TUNNEL_TOKEN`). That's how `goarium.com` does it. Don't reuse a tunnel shared with another project:
   connectors sharing a token are replicas, so this one would also get that project's traffic and fail it.
3. Set `GRAFANA_PUBLIC_URL` and `PROMETHEUS_PUBLIC_URL` to the `https://` hostnames: in `.env` locally, or as the
   repository variables of the same names, which the deploy job passes to compose. Grafana needs its root URL to
   match, or its redirects and CSRF check fail.
4. Check from a private window: each hostname should show Cloudflare's sign-in page first, and `curl -I` on it
   should get a redirect to `<team>.cloudflareaccess.com`, never a 200 from Grafana or Prometheus.

The site's `/admin` page (for accounts made with `./admin`) doesn't proxy either tool: the API queries them over
the compose network for the dashboard list and target health, and links to the public hostnames.

## Sign-up email and bot check

Sign-up emails a link to confirm the address, and "Forgot password?" emails a reset link, both through
[Resend](https://resend.com). Sign-up and the reset request also pass a
[Cloudflare Turnstile](https://developers.cloudflare.com/turnstile/) check. Without the keys below, everything still
works locally: there's no bot check, and each email (link included) is written to the backend's log, so
`docker compose logs backend | grep "email not sent"` gives you the link.

1. **Resend:** create an account, then **Domains → Add domain** `goarium.com`. Add the DNS records it lists (SPF,
   DKIM and, if offered, a return-path `MX`) in Cloudflare DNS, *DNS only* (grey cloud), and wait for *Verified*.
   **API Keys → Create**, with *Sending access* restricted to that domain.
2. **Turnstile:** in the Cloudflare dashboard, **Turnstile → Add widget**, hostnames `goarium.com` and `localhost`,
   mode *Managed*. Copy the site key and secret key.
3. Set them as repository secrets `RESEND_API_KEY` and `TURNSTILE_SECRET_KEY`, and repository variables
   `TURNSTILE_SITE_KEY` and `EMAIL_FROM` (e.g. `arium <no-reply@goarium.com>`); or in `.env` locally. The deploy
   job passes them to compose.

Links in the emails point at `FRONTEND_URL`. The app's Content-Security-Policy (`arium/vite.config.js`) allows
Turnstile's script and frame from `challenges.cloudflare.com`, which the sign-up and password pages load.

## PR previews on the LAN

Every pull request from a branch of this repo is tested and then deployed on the Mac by
`.github/workflows/preview.yaml`, so it can be tried in a browser before it's merged:

- **Where:** `http://<mac>.local:<4000 + PR number>` (e.g. `http://mac-server.local:4047` for #47), or the Mac's LAN IP
  on the same port. The link is on the PR as the `preview` environment's deployment, and in the run's summary.
- **What:** the PR merged into its base, built into `arium-preview-react:pr-<n>` and `arium-preview-backend:pr-<n>`,
  run as Compose project `arium-pr-<n>` from `compose.preview.yaml`: app, backend and a mongo of its own. No
  collector, Grafana or Prometheus; `check-configs.sh` still validates the observability configs.
- **Data:** each deploy replaces the preview's mongo with a copy of production's database (every collection but
  `user_tokens`). The backend never gets a production connection string, so whatever you do in the preview (sign
  up, post, vote, edit as admin) changes only the copy, and the next push to the PR starts from a fresh copy.
  Production accounts can sign in with their usual passwords; sessions don't carry over (different `JWT_SECRET`).
- **Email:** never sent. Verification and reset links are in the backend's log:
  `docker logs arium-pr-<n>-backend-1 2>&1 | grep "email not sent"`.
- **Cleanup:** closing or merging the PR removes the stack, its volume and its images. If the runner was offline
  then, remove it by hand: `docker compose -p arium-pr-<n> down -v`.

One-time setup:

1. **Read-only Atlas user.** In Atlas, **Database Access → Add new database user**, built-in role *Only read any
   database*, or a custom role with `read` on `arium` only. Its connection string (no write access, so a mistake
   can't modify production) goes in a secret `PREVIEW_SOURCE_MONGO_URI` of a GitHub environment named `preview`
   (**Settings → Environments**; the first run creates it). The Mac's IP is already on the Atlas access list.
2. Optional: `PREVIEW_JWT_SECRET` in the same environment (`openssl rand -hex 32`), so sessions survive a redeploy;
   variables `PREVIEW_HOST` (if browsers reach the Mac by a name other than its Bonjour `.local` one),
   `PREVIEW_PORT_BASE` (default 4000) and `PREVIEW_SOURCE_MONGO_DB` (default `arium`).
3. **Keep forks off the runner.** The repo is public and the runner is the production machine. The workflow skips
   PRs from forks, but a fork's PR can edit the workflow itself, so in **Settings → Actions → General → Approval
   for running fork pull request workflows** choose *Require approval for all external contributors*, and don't
   approve runs you haven't read.
4. If LAN browsers can't connect, allow incoming connections for Docker in **System Settings → Network →
   Firewall → Options**.

Anyone on the LAN can open a preview, over plain HTTP, and it holds a copy of user data (names, emails, password
hashes, forum posts). Use it on a network you trust.

## Caveats

- Grafana's admin password defaults to `admin`. Grafana and Prometheus publish ports on 127.0.0.1 only, but the
  `cloudflared` service can route public hostnames to them (`grafana:3000`, `prometheus:9090`). Put those behind a
  Cloudflare Access policy, since Prometheus has no auth at all and Grafana lets anyone who reaches it view
  dashboards without signing in, and set `GRAFANA_ADMIN_PASSWORD`.
- MongoDB has no authentication, so it's published on 127.0.0.1:27017 only, like the API on 127.0.0.1:8080. Only the
  app's port 3000 listens on all interfaces, for the Cloudflare Tunnel connector to reach through `host.docker.internal`.
- `depends_on: mongo` only orders startup; mongo and backend have no healthcheck. The backend can start before MongoDB accepts
  connections, and `restart: unless-stopped` retries it.
