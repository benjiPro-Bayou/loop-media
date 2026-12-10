#!/bin/bash
# One-shot job: sets the docs-proxy client secret and creates the
# development users, with passwords from Vault, and adds new clients. Users with a staff, admin,
# finance, moderator, support or ads role must enrol an OTP app at first sign-in (MFA).
set -euo pipefail
KC="/opt/keycloak/bin/kcadm.sh"
CFG=(--config /tmp/kcadm.config)
S=/run/secrets

for _ in $(seq 60); do
  "$KC" config credentials "${CFG[@]}" --server http://keycloak:8080/auth --realm master \
    --user admin --password "$(cat "$S/admin-password")" >/dev/null 2>&1 && break
  sleep 2
done

# Add clients and roles that are new in loop-realm.json to an existing
# realm (Keycloak imports the file only when the realm is first created).
"$KC" create partialImport "${CFG[@]}" -r loop -s ifResourceExists=SKIP -o \
  -f /etc/keycloak-init/loop-realm.json >/dev/null

# Token policy (also in loop-realm.json, which only applies to a new
# realm): 10-minute access tokens; a refresh token works once and each
# refresh returns a new one, so a stolen refresh token is caught on reuse.
"$KC" update realms/loop "${CFG[@]}" -s accessTokenLifespan=600 -s revokeRefreshToken=true -s refreshTokenMaxReuse=0
# Self sign-up for the apps' "Sign up" screens (OIDC prompt=create).
"$KC" update realms/loop "${CFG[@]}" -s registrationAllowed=true

cid=$("$KC" get clients "${CFG[@]}" -r loop -q clientId=docs-proxy --fields id --format csv --noquotes)
"$KC" update "clients/$cid" "${CFG[@]}" -r loop -s "secret=$(cat "$S/docs-proxy-client-secret")"

user() { # name password-file roles...
  local name=$1 pwfile=$2; shift 2
  local id
  id=$("$KC" get users "${CFG[@]}" -r loop -q "username=$name" -q exact=true --fields id --format csv --noquotes)
  if [ -z "$id" ]; then
    "$KC" create users "${CFG[@]}" -r loop -s "username=$name" -s enabled=true \
      -s "email=$name@loop.test" -s emailVerified=true -s firstName=Dev -s "lastName=$name" >/dev/null
    id=$("$KC" get users "${CFG[@]}" -r loop -q "username=$name" -q exact=true --fields id --format csv --noquotes)
    if [ $# -gt 0 ]; then
      "$KC" update "users/$id" "${CFG[@]}" -r loop -s 'requiredActions=["CONFIGURE_TOTP"]'
    fi
  fi
  "$KC" set-password "${CFG[@]}" -r loop --userid "$id" --new-password "$(cat "$S/$pwfile")"
  for role in "$@"; do
    "$KC" add-roles "${CFG[@]}" -r loop --uid "$id" --rolename "$role"
  done
}
user creator creator-password
user staff staff-password staff moderator support ads
user finance finance-password finance
user finance-approver finance-approver-password finance
user admin admin-user-password admin staff
echo "keycloak ready"
