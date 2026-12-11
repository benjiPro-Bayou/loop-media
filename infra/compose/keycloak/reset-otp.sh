#!/bin/bash
# Development only: removes a dev user's OTP device (and security keys) and asks them to enrol
# again at next sign-in, so end-to-end tests can enrol a known secret.
# With --no-enrol the device is removed and nothing is asked at next
# sign-in (for users without a staff role). Run through
# infra/compose/dev-reset-otp.sh.
set -euo pipefail
[[ ${1:-} =~ ^[a-z-]+$ ]] || { echo "usage: reset-otp.sh <username> [--no-enrol]" >&2; exit 2; }
KC="/opt/keycloak/bin/kcadm.sh"
CFG=(--config /tmp/kcadm.config)
"$KC" config credentials "${CFG[@]}" --server http://keycloak:8080/auth --realm master \
  --user admin --password "$(cat /run/secrets/admin-password)" >/dev/null 2>&1
id=$("$KC" get users "${CFG[@]}" -r loop -q "username=$1" -q exact=true --fields id --format csv --noquotes)
[ -n "$id" ] || { echo "no such user: $1" >&2; exit 1; }
"$KC" get "users/$id/credentials" "${CFG[@]}" -r loop --fields id,type --format csv --noquotes |
  while IFS=, read -r cred type; do
    case "$type" in otp | webauthn) "$KC" delete "users/$id/credentials/$cred" "${CFG[@]}" -r loop ;; esac
  done
if [ "${2:-}" = --no-enrol ]; then
  "$KC" update "users/$id" "${CFG[@]}" -r loop -s 'requiredActions=[]'
else
  "$KC" update "users/$id" "${CFG[@]}" -r loop -s 'requiredActions=["CONFIGURE_TOTP"]'
fi
"$KC" delete "users/$id/sessions" "${CFG[@]}" -r loop >/dev/null 2>&1 || "$KC" create "users/$id/logout" "${CFG[@]}" -r loop >/dev/null 2>&1 || true
