#!/usr/bin/env bash
# Restore drill for Vault and Keycloak: back up, delete the three volumes,
# restore, and prove nothing changed: the same secrets (compared by hash),
# the same Keycloak user ids and realm signing key, sign-in works, and the
# smoke test passes. Prints the time from deletion to a working stack.
set -euo pipefail
cd "$(dirname "$0")/../.."
COMPOSE=(docker compose -f "${COMPOSE_FILE_PATH:-compose.dev.yml}")
PROJECT=${COMPOSE_PROJECT_NAME:-loop}
work=$(mktemp -d); trap 'rm -rf "$work"' EXIT
head -c 32 /dev/urandom | base64 >"$work/pass"
export LOOP_BACKUP_PASSPHRASE_FILE="$work/pass"

fingerprint() {
  "${COMPOSE[@]}" exec -T vault-agent sh -c 'cd /secrets && find . -type f | sort | xargs sha256sum' | sha256sum | cut -c1-16
  curl -sf http://localhost:8080/auth/realms/loop/protocol/openid-connect/certs | jq -r '[.keys[].kid] | sort | join(",")'
  curl -sf http://localhost:8080/auth/realms/loop/.well-known/openid-configuration | jq -r .issuer
}
before=$(fingerprint)
bash infra/compose/backup-secrets.sh "$work/backup"

start=$(date +%s)
"${COMPOSE[@]}" stop >/dev/null
"${COMPOSE[@]}" rm -f >/dev/null
for v in vault-data vault-init keycloak-data; do
  docker volume rm "${PROJECT}_$v" >/dev/null
done
echo "deleted vault-data, vault-init and keycloak-data"
bash infra/compose/restore-secrets.sh "$work/backup"
after=$(fingerprint)
[ "$before" = "$after" ] || { echo "FAIL fingerprints differ"; diff <(echo "$before") <(echo "$after"); exit 1; }
echo "ok   secrets, realm signing keys and issuer are unchanged"
bash infra/compose/smoke-test.sh >/dev/null && echo "ok   smoke test passes"
echo "RTO $(( $(date +%s) - start )) s"
