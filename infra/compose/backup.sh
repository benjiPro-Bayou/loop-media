#!/usr/bin/env bash
# Back up the development stack's business data to a folder on the host:
#   postgres-loop.dump   pg_dump of database "loop" (custom format)
#   minio/<bucket>/      every object in every bucket (mc mirror)
#   manifest.txt         row counts, object count, audit head, timestamp
#
# Usage: bash infra/compose/backup.sh [target-dir]   (default backups/<UTC time>)
#
# Not included, on purpose: Vault and Keycloak. Their data volumes hold
# secrets; back them up with the volume procedure in
# docs/backup-and-restore.md and keep them apart from this folder.
set -euo pipefail
COMPOSE=(docker compose -f "${COMPOSE_FILE_PATH:-compose.dev.yml}")
STAMP=$(date -u +%Y%m%dT%H%M%SZ)
DIR=${1:-backups/$STAMP}
mkdir -p "$DIR/minio"
DIR=$(cd "$DIR" && pwd)
umask 077

psql() { "${COMPOSE[@]}" exec -T postgres psql -U postgres -d loop -At "$@"; }

echo "backup to $DIR"
start=$(date +%s)
"${COMPOSE[@]}" exec -T postgres pg_dump -U postgres -d loop -Fc >"$DIR/postgres-loop.dump"
echo "postgres: $(du -h "$DIR/postgres-loop.dump" | cut -f1)"

# mc runs in the minio-init image, with the root credentials from its own
# secrets folder; objects are written to the mounted backup folder.
"${COMPOSE[@]}" run --rm --no-deps -T --user "$(id -u):$(id -g)" -v "$DIR/minio:/backup" --entrypoint /bin/sh minio-init -c '
  set -eu; export MC_CONFIG_DIR=/tmp/mc
  mc alias set loop http://minio:9000 "$(cat /run/secrets/root-user)" "$(cat /run/secrets/root-password)" >/dev/null
  for b in $(mc ls loop | awk "{print \$NF}" | tr -d /); do
    mc mirror --quiet --overwrite "loop/$b" "/backup/$b" >/dev/null
  done
  # mc mirror can exit 0 after a failed copy: compare counts.
  want=$(mc ls --recursive loop | wc -l); got=$(find /backup -type f | wc -l)
  [ "$want" = "$got" ] || { echo "minio: copied $got of $want objects" >&2; exit 1; }
  echo "minio: $got objects"'

{
  echo "taken_at=$STAMP"
  psql <<'SQL'
SELECT 'videos=' || count(*) FROM content.videos;
SELECT 'comments=' || count(*) FROM social.comments;
SELECT 'journal_entries=' || count(*) FROM payments.journal_entries;
SELECT 'payouts=' || count(*) FROM payments.payouts;
SELECT 'connectors=' || count(*) FROM integrations.connectors;
SELECT 'audit_rows=' || count(*) FROM audit.events;
SELECT 'audit_head=' || coalesce(encode(hash, 'hex'), '') FROM audit.events ORDER BY seq DESC LIMIT 1;
SQL
  echo "objects=$(find "$DIR/minio" -type f | wc -l)"
} >"$DIR/manifest.txt"
echo "done in $(( $(date +%s) - start ))s"
cat "$DIR/manifest.txt"
