# DevOps (`devops/`)

This directory holds everything needed to build, deploy and run Arium. Today that's Docker Compose, deployed by
GitHub Actions to a self-hosted runner. `kubernetes/` holds Kustomize manifests, so far for the collector only, and `jenkins/`
is a placeholder for upcoming work that isn't in the repository yet.

| Directory | Status | Contents |
|---|---|---|
| [`docker/`](docker) | in use | Dockerfiles for the frontend, API and collector, and the Compose stack |
| [`observability/`](observability) | in use | Prometheus (scrape config, SLO rules and their tests), Alertmanager, Loki, Tempo and Alloy configs, Grafana datasources and dashboards |
| [`terraform/`](terraform) | in use | The news collector on AWS Lambda, scheduled by EventBridge, writing to MongoDB Atlas and archiving to S3; a `bootstrap/` stack for the state and archive buckets and CI permissions |
| `jenkins/` | planned | Jenkins pipeline |
| [`kubernetes/`](kubernetes) | in progress | Kustomize manifests: the collector as a `CronJob`; the rest of the stack is planned |

## Software stack

| | |
|---|---|
| Containers | Docker, multi-stage builds, non-root runtime users |
| Orchestration | Docker Compose (`devops/docker/compose.yaml`) |
| CI/CD | GitHub Actions ([`.github/workflows/deploy-local.yaml`](../.github/workflows/deploy-local.yaml)) on a **self-hosted** runner |
| Secrets | `JWT_SECRET` comes from a GitHub Actions secret in CI, and from `devops/docker/.env` locally |
| Observability | OpenTelemetry metrics → Prometheus, JSON logs via `log/slog` → Alloy → Loki, OTLP traces → Tempo, SLO burn-rate alerts → Alertmanager, all in Grafana |

## CI/CD pipeline

Every push to `main` (or a manual `workflow_dispatch`) tests the backend and then redeploys the stack on the
machine that hosts the runner. A newer push cancels a deploy that's still in progress.

```mermaid
flowchart LR
    push["push to main<br/>or manual run"] --> test

    subgraph test ["job: test (10 min limit)"]
        direction TB
        mongo["start throwaway Mongo<br/>on port 27018"] --> fmt["gofmt check"] --> vet["go vet"] --> build["go build"] --> unit["unit tests"] --> integ["integration tests<br/>against Mongo on 27018"]
        integ --> stop["remove Mongo<br/>always runs"]
    end

    test -- "passes" --> deploy

    subgraph deploy ["job: deploy (15 min limit)"]
        direction TB
        verify["docker / compose versions"] --> images["docker compose build"] --> promtool["promtool check config<br/>+ test rules"] --> checks["amtool, loki, alloy<br/>config checks"] --> up["docker compose up -d<br/>--remove-orphans"] --> restart["restart the<br/>observability services"] --> verify2["running configs<br/>match"] --> status["compose ps +<br/>recent logs"] --> prune["docker image prune"]
    end

    deploy --> stack[("running stack:<br/>app · backend · mongo · collector<br/>prometheus · alertmanager · loki · tempo · alloy · grafana")]
```

- **Why port 27018:** the test job's MongoDB uses host port 27018 because the deployed stack's MongoDB already
  holds 27017 on the same machine.
- **Deploying means replacing in place:** `compose up -d` recreates only containers whose image or configuration
  changed. Named volumes (`mongo_data`, `collector_data`, and one per observability service) survive redeploys.
  The observability services read their config from bind mounts, so `compose up` doesn't recreate them when only
  those files change. The deploy job therefore restarts them. `SIGHUP` isn't enough: checkout replaces a changed
  file, and a single-file mount keeps showing the old one until the container restarts. Grafana also reloads dashboards from disk every
  30s.
- **Config checks before deploying:** `promtool check config` and `promtool test rules` (the SLO alert unit
  tests), `amtool check-config`, `loki -verify-config` and `alloy fmt`. A failure stops the deploy before
  `compose up`, so the running stack is left as it was.
- **Not in CI yet:** frontend lint and build checks, and a post-deploy health check against `/health`.

See [`docker/README.md`](docker) for the services, images and volumes.
