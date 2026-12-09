#!/usr/bin/env bash
# Back up the Vault and Keycloak volumes of the development stack (every
# secret, the unseal key, users, OTP enrolments and realm keys). Stops
# Vault and Keycloak for a consistent copy, then starts the stack again.
# The archives are encrypted with AES-256 (openssl, PBKDF2) using the
# passphrase in LOOP_BACKUP_PASSPHRASE_FILE; keep them apart from the data
# backups (backup.sh) and keep the passphrase somewhere else again.
#
#   LOOP_BACKUP_PASSPHRASE_FILE=~/loop-backup.pass bash infra/compose/backup-secrets.sh [dir]
set -euo pipefail
COMPOSE=(docker compose -f "${COMPOSE_FILE_PATH:-compose.dev.yml}")
PROJECT=${COMPOSE_PROJECT_NAME:-loop}
PASS=${LOOP_BACKUP_PASSPHRASE_FILE:?set LOOP_BACKUP_PASSPHRASE_FILE to a file holding the passphrase}
[ -s "$PASS" ] || { echo "passphrase file is empty: $PASS" >&2; exit 2; }
DIR=${1:-secrets-backup/$(date -u +%Y%m%dT%H%M%SZ)}
umask 077
mkdir -p "$DIR"
DIR=$(cd "$DIR" && pwd)
"${COMPOSE[@]}" stop vault-agent vault keycloak >/dev/null
for v in vault-data vault-init keycloak-data; do
  docker run --rm -v "${PROJECT}_$v:/v:ro" alpine:3.22 tar czf - -C /v . |
    openssl enc -aes-256-cbc -pbkdf2 -iter 600000 -salt -pass "file:$PASS" -out "$DIR/$v.tgz.enc"
  echo "$v: $(du -h "$DIR/$v.tgz.enc" | cut -f1)"
done
"${COMPOSE[@]}" up -d --no-build --wait >/dev/null
echo "secrets backup in $DIR"
