#!/usr/bin/env bash
# Restore the Vault and Keycloak volumes from backup-secrets.sh archives.
# Stops the stack, replaces the three volumes' contents, starts the stack.
#   LOOP_BACKUP_PASSPHRASE_FILE=~/loop-backup.pass bash infra/compose/restore-secrets.sh <dir>
set -euo pipefail
COMPOSE=(docker compose -f "${COMPOSE_FILE_PATH:-compose.dev.yml}")
PROJECT=${COMPOSE_PROJECT_NAME:-loop}
PASS=${LOOP_BACKUP_PASSPHRASE_FILE:?set LOOP_BACKUP_PASSPHRASE_FILE}
DIR=${1:?usage: restore-secrets.sh <backup-dir>}
for v in vault-data vault-init keycloak-data; do
  [ -s "$DIR/$v.tgz.enc" ] || { echo "missing $DIR/$v.tgz.enc" >&2; exit 2; }
  # Decrypt first, so a wrong passphrase stops before anything is replaced.
  openssl enc -d -aes-256-cbc -pbkdf2 -iter 600000 -pass "file:$PASS" -in "$DIR/$v.tgz.enc" | gzip -t
done
"${COMPOSE[@]}" stop >/dev/null
for v in vault-data vault-init keycloak-data; do
  docker volume create "${PROJECT}_$v" >/dev/null
  openssl enc -d -aes-256-cbc -pbkdf2 -iter 600000 -pass "file:$PASS" -in "$DIR/$v.tgz.enc" |
    docker run --rm -i -v "${PROJECT}_$v:/v" alpine:3.22 sh -c 'find /v -mindepth 1 -delete && tar xzf - -C /v'
  echo "restored $v"
done
"${COMPOSE[@]}" up -d --no-build --wait >/dev/null
echo "stack up"
