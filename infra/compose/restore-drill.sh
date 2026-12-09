#!/usr/bin/env bash
# Restore drill: back up, lose the PostgreSQL and MinIO volumes, restore,
# verify. Prints the measured restore time (RTO). Destroys the stack's
# PostgreSQL and MinIO data in between: run it on a development or test
# stack only.
set -euo pipefail
COMPOSE=(docker compose -f "${COMPOSE_FILE_PATH:-compose.dev.yml}")
DIR=$(mktemp -d)/drill
bash infra/compose/backup.sh "$DIR"
start=$(date +%s)
"${COMPOSE[@]}" stop
"${COMPOSE[@]}" rm -f postgres minio migrate minio-init >/dev/null
project=$("${COMPOSE[@]}" config --format json | python3 -c 'import json,sys; print(json.load(sys.stdin)["name"])')
docker volume rm "${project}_postgres-data" "${project}_minio-data"
"${COMPOSE[@]}" up -d --wait vault vault-agent
bash infra/compose/restore.sh "$DIR"
bash infra/compose/smoke-test.sh
echo "restore drill passed: RTO $(( $(date +%s) - start ))s from volume loss to a verified stack"
