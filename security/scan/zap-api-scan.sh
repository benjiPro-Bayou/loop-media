#!/usr/bin/env bash
# OWASP ZAP API scan of core-api, driven by the OpenAPI contract, against
# the running development stack. ZAP sends a signed-in creator's token
# with every request, so it tests the authenticated surface. Reports (HTML
# and JSON) go to backups/zap/ (ignored by git). Exits non-zero on a FAIL.
# Rules tuned for this API are in security/scan/zap-rules.tsv.
#   bash security/scan/zap-api-scan.sh
set -euo pipefail
cd "$(dirname "$0")/../.."
COMPOSE=(docker compose -f "${COMPOSE_FILE_PATH:-compose.dev.yml}")
BASE=${LOOP_BASE_URL:-http://localhost:8080}
password=$("${COMPOSE[@]}" exec -T vault-agent cat /secrets/keycloak-init/creator-password)
token=$(curl -sf "$BASE/auth/realms/loop/protocol/openid-connect/token" -d grant_type=password -d client_id=loop-dev-cli \
  -d username=creator --data-urlencode "password=$password" | jq -r .access_token)
[ -n "$token" ] && [ "$token" != null ] || { echo "sign in failed" >&2; exit 1; }
mkdir -p backups/zap && chmod 777 backups/zap
# The live event stream (/events, ADR 0032) stays open until the token
# expires, so every attack request on it would hang until ZAP's timeout;
# its auth and limits are covered by the integration tests instead.
# Closing the account (ADR 0066) is left out too: it would answer the rest
# of the scan, and the load test after it, with 403 account-closed.
awk '/^  \/(events|users\/me\/closure):$/ {skip=1; next} skip && /^(  \/)?[a-z]/ {skip=0} !skip' \
  backend/api/openapi/core-api.v1.yaml > backups/zap/openapi.yaml
grep -qE '^  /(events|users/me/closure):' backups/zap/openapi.yaml && { echo "could not drop paths from the ZAP spec" >&2; exit 1; }
cp security/scan/zap-rules.tsv backups/zap/rules.tsv
docker run --rm --network host -v "$PWD/backups/zap:/zap/wrk:rw" \
  -e ZAP_AUTH_HEADER=Authorization -e ZAP_AUTH_HEADER_VALUE="Bearer $token" \
  zaproxy/zap-stable:2.17.0 zap-api-scan.py -t /zap/wrk/openapi.yaml -f openapi -O "$BASE" \
  -c rules.tsv -r zap-report.html -J zap-report.json -I -d 2>&1 | tee backups/zap/zap.log | grep -E '^(PASS|WARN|FAIL|INFO|IGNORE)' | grep -v '^PASS' || true
# -I: warnings do not fail the run; FAILs (see zap-rules.tsv) do. Every
# WARN is triaged in docs/reports/security-assessment-2026-12-08.md.
fails=$(sed -nE 's/.*FAIL-NEW: ([0-9]+).*/\1/p' backups/zap/zap.log | tail -1)
echo "ZAP failures: ${fails:-unknown} (report: backups/zap/zap-report.html)"
[ "${fails:-1}" = 0 ]
