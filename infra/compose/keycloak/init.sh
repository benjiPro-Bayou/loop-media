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

# core-api's staff directory service account (ADR 0026): it reads users
# and changes realm-role mappings for the admin Roles screen, nothing else.
cid=$("$KC" get clients "${CFG[@]}" -r loop -q clientId=core-api-directory --fields id --format csv --noquotes)
"$KC" update "clients/$cid" "${CFG[@]}" -r loop -s "secret=$(cat "$S/keycloak-directory-secret")"
"$KC" add-roles "${CFG[@]}" -r loop --uusername service-account-core-api-directory --cclientid realm-management \
  --rolename view-users --rolename query-users --rolename manage-users --rolename view-realm
# Keycloak 26.8.2+ admits Admin API tokens only with the kc-admin-api scope
# (and its audience); new realms get it from loop-realm.json.
sid=$("$KC" get client-scopes "${CFG[@]}" -r loop --fields id,name --format csv --noquotes | grep ',kc-admin-api$' | cut -d, -f1)
"$KC" update "clients/$cid/default-client-scopes/$sid" "${CFG[@]}" -r loop

# Date of birth (OIDC claim "birthdate", LIVE eligibility, ADR 0020) and
# country (claim "country", ad targeting, ADR 0019): optional user-profile
# attributes, asked at sign-up and editable in the account console, sent to
# core-api in the apps' access tokens.
"$KC" update users/profile "${CFG[@]}" -r loop -f /etc/keycloak-init/user-profile.json
for client in web-client mobile-client loop-dev-cli; do
  cid=$("$KC" get clients "${CFG[@]}" -r loop -q "clientId=$client" --fields id --format csv --noquotes)
  have=$("$KC" get "clients/$cid/protocol-mappers/models" "${CFG[@]}" -r loop --fields name --format csv --noquotes)
  for attr in birthdate country; do
    if ! grep -qx "$attr" <<<"$have"; then
      "$KC" create "clients/$cid/protocol-mappers/models" "${CFG[@]}" -r loop -s "name=$attr" -s protocol=openid-connect \
        -s protocolMapper=oidc-usermodel-attribute-mapper \
        -s "config={\"user.attribute\":\"$attr\",\"claim.name\":\"$attr\",\"jsonType.label\":\"String\",\"access.token.claim\":\"true\",\"id.token.claim\":\"false\",\"userinfo.token.claim\":\"true\"}" >/dev/null
    fi
  done
done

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
  # An adult date of birth, so development users can go LIVE.
  "$KC" update "users/$id" "${CFG[@]}" -r loop -s 'attributes.birthdate=["1990-01-01"]' -s 'attributes.country=["US"]'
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
