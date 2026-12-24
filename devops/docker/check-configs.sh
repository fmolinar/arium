#!/usr/bin/env bash
# Validates the observability configs that compose.yaml bind-mounts, using the
# same images the stack runs, without starting anything long-lived. Run it from
# devops/docker. The production deploy runs it before `compose up`, so a bad
# config leaves the running stack as it was; PR previews run it under their own
# COMPOSE_PROJECT_NAME, so they never touch production's containers.
set -euo pipefail
cd "$(dirname "$0")"

# compose.yaml refuses to load without JWT_SECRET; nothing here starts the
# backend, so any value will do when the caller has none.
export JWT_SECRET="${JWT_SECRET:-config-check}"

run() { docker compose run --rm --no-deps "$@"; }

# check config also checks the rule files it loads.
run --entrypoint promtool prometheus check config /etc/prometheus/prometheus.yml
run --entrypoint promtool prometheus test rules /etc/prometheus/rules/tests/slo_test.yml
run --entrypoint amtool alertmanager check-config /etc/alertmanager/alertmanager.yml
run loki -config.file=/etc/loki/loki.yaml -verify-config
run alloy fmt /etc/alloy/config.alloy > /dev/null
echo "Observability configs OK"
