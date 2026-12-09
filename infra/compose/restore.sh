#!/usr/bin/env bash
# Restore PostgreSQL and MinIO from a folder written by backup.sh into a
# stack whose PostgreSQL and MinIO volumes are empty (new machine, or the
# volumes were lost). Vault must already hold the stack's secrets (restore
# Vault first if it was lost too: docs/backup-and-restore.md).
#
# Usage: bash infra/compose/restore.sh <backup-dir>
set -euo pipefail
COMPOSE=(docker compose -f "${COMPOSE_FILE_PATH:-compose.dev.yml}")
DIR=$(cd "${1:?usage: restore.sh <backup-dir>}" && pwd)
[ -f "$DIR/postgres-loop.dump" ] || { echo "no postgres-loop.dump in $DIR" >&2; exit 1; }
start=$(date +%s)
psql() { "${COMPOSE[@]}" exec -T postgres psql -U postgres -d loop -At "$@"; }

# 1. PostgreSQL first, before migrate can create empty tables.
"${COMPOSE[@]}" up -d --wait postgres
tables=$(psql -c "SELECT count(*) FROM pg_tables WHERE schemaname NOT IN ('pg_catalog','information_schema')")
[ "$tables" = 0 ] || { echo "database loop is not empty ($tables tables); refusing to restore over it" >&2; exit 1; }
"${COMPOSE[@]}" exec -T postgres pg_restore -U postgres -d loop --exit-on-error <"$DIR/postgres-loop.dump"
echo "postgres restored"

# 2. MinIO: start it, recreate buckets and the core-api user (minio-init),
#    then copy the objects back.
"${COMPOSE[@]}" up -d minio
"${COMPOSE[@]}" up --no-deps minio-init >/dev/null
"${COMPOSE[@]}" run --rm --no-deps -T -v "$DIR/minio:/backup:ro" --entrypoint /bin/sh minio-init -c '
  set -eu; export MC_CONFIG_DIR=/tmp/mc
  mc alias set loop http://minio:9000 "$(cat /run/secrets/root-user)" "$(cat /run/secrets/root-password)" >/dev/null
  for d in /backup/*/; do
    [ -d "$d" ] || continue
    b=$(basename "$d")
    mc mb --ignore-existing "loop/$b" >/dev/null
    mc mirror --quiet --overwrite "$d" "loop/$b" >/dev/null
  done
  want=$(find /backup -type f | wc -l); got=$(mc ls --recursive loop | wc -l)
  [ "$want" = "$got" ] || { echo "minio: restored $got of $want objects" >&2; exit 1; }
  echo "minio restored: $got objects"'

# 3. Everything else.
"${COMPOSE[@]}" up -d --wait
echo "stack up in $(( $(date +%s) - start ))s"

# 4. Compare with the backup manifest.
"${COMPOSE[@]}" exec -T core-api /core-api audit-verify >/dev/null || { echo "audit chain broken after restore" >&2; exit 1; }
# Search indexes are not backed up; queue them to be rebuilt (ADR 0014).
"${COMPOSE[@]}" exec -T core-api /core-api search-reindex >/dev/null
want=$(grep -E '^(videos|comments|journal_entries|payouts|connectors|audit_rows|audit_head)=' "$DIR/manifest.txt")
got=$(psql <<'SQL'
SELECT 'videos=' || count(*) FROM content.videos;
SELECT 'comments=' || count(*) FROM social.comments;
SELECT 'journal_entries=' || count(*) FROM payments.journal_entries;
SELECT 'payouts=' || count(*) FROM payments.payouts;
SELECT 'connectors=' || count(*) FROM integrations.connectors;
SELECT 'audit_rows=' || count(*) FROM audit.events;
SELECT 'audit_head=' || coalesce(encode(hash, 'hex'), '') FROM audit.events ORDER BY seq DESC LIMIT 1;
SQL
)
if [ "$want" != "$got" ]; then
  echo "restored data differs from the manifest:"; diff <(echo "$want") <(echo "$got") || true; exit 1
fi
echo "restored data matches the manifest; audit chain intact"
echo "restore finished in $(( $(date +%s) - start ))s"
