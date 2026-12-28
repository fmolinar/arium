# 2026-12-28: goarium.com down after the Loki/Tempo deploy

**Impact:** goarium.com answered 502 for about 4 minutes (19:11 to 19:16 UTC). Prometheus was down for the same
time. The database was not affected.

**Cause:** a helper service, `tempo-init`, ran a command its image doesn't have. Docker Compose stopped partway
through the deploy, leaving the new website container created but not started.

## Timeline (UTC)

| Time | Event |
| --- | --- |
| 19:05:07 | #37 (Loki, Tempo, Alloy, Alertmanager) is merged and the production deploy starts |
| 19:11:44 | `docker compose up -d` begins replacing `arium-react` and `arium-prometheus`; the old containers stop |
| 19:11:54 | `arium-tempo-init` fails, Compose aborts and the deploy job fails; the site answers 502 |
| 19:16 | `arium-react`, `arium-prometheus` and `arium-loki` are started by hand; the site answers 200 |
| 19:17 | Tempo and Alloy are running and Grafana is restarted; metrics, logs and traces all verified |

## What happened

#37 added `tempo-init`, a one-off container meant to give Tempo's data volume to UID 10001 before Tempo started:

```yaml
image: grafana/tempo:2.10.10
entrypoint: ["chown", "10001:10001", "/var/tempo"]
```

That image has no `chown`, so the container couldn't start:

```text
exec: "chown": executable file not found in $PATH
```

Compose creates every replacement container first, then starts them. The error came in between, so it left
`arium-react`, `arium-prometheus`, `arium-loki`, `arium-tempo` and `arium-alloy` created but never started.
The Cloudflare Tunnel was up but had no app to reach, hence the 502. The app itself was fine.

## Why it wasn't caught

- The stack in #37 had never been started: its description says `docker compose up` was not run.
- PRs had no CI at the time.
- The deploy's config checks use `docker compose run --no-deps`, which skips `tempo-init`.

## Fix

Remove `tempo-init`. It isn't needed: `/var/tempo` already belongs to UID 10001 in the Tempo image, and Docker
copies that ownership to a new volume. Checked by starting Tempo alone on an empty volume: it became ready with
no permission errors.

## Follow-ups (not done here)

- Start the observability services in PR previews. They run only the app, API and MongoDB, so they wouldn't have
  caught this.
- Check the public URL at the end of the deploy job, and start the app even when an observability service fails.
- Give Alertmanager somewhere to send alerts. It has no notification integration, so nobody was told.
