#!/usr/bin/env bash
# Runs the k6 load test (backend/test/load/feed.js) against the running
# development stack, in the grafana/k6 image. Seed sample data first
# (infra/compose/seed.sh). Writes the full k6 summary to backups/ (ignored
# by git) and exits non-zero if a threshold fails.
#   bash infra/compose/load-test.sh            # 60 s of steady load
#   LOOP_DURATION=10s bash infra/compose/load-test.sh
set -euo pipefail
cd "$(dirname "$0")/../.."
COMPOSE=(docker compose -f "${COMPOSE_FILE_PATH:-compose.dev.yml}")
password=$("${COMPOSE[@]}" exec -T vault-agent cat /secrets/keycloak-init/creator-password)
mkdir -p backups/load
docker run --rm --network host -u "$(id -u):$(id -g)" \
  -e LOOP_PASSWORD="$password" -e LOOP_BASE_URL="${LOOP_BASE_URL:-http://localhost:8080}" -e LOOP_DURATION="${LOOP_DURATION:-60s}" \
  -v "$PWD/backend/test/load:/scripts:ro" -v "$PWD/backups/load:/out" \
  grafana/k6:1.4.2 run --quiet /scripts/feed.js
