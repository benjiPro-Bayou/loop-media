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

# "Forgot password?" on the sign-in page emails a link (ADR 0061).
# Development mail goes to Mailpit (http://localhost:8025). The link sets a
# new password only: it never resets the second factor, so an email account
# alone cannot get into a staff account.
"$KC" update realms/loop "${CFG[@]}" -s resetPasswordAllowed=true -s actionTokenGeneratedByUserLifespan=1800 \
  -s smtpServer.host=mailpit -s smtpServer.port=1025 -s smtpServer.starttls=true -s smtpServer.auth=true \
  -s smtpServer.user=loop-mail -s "smtpServer.password=$(cat "$S/smtp-password")" \
  -s smtpServer.from=no-reply@loop.test -s smtpServer.fromDisplayName=Loop
"$KC" get "authentication/flows/reset%20credentials/executions" "${CFG[@]}" -r loop --fields id,displayName,level --format csv --noquotes |
  while IFS=, read -r id name level; do
    if [ "$level:$name" = "0:Reset - Conditional OTP" ]; then
      "$KC" update "authentication/flows/reset%20credentials/executions" "${CFG[@]}" -r loop -b "{\"id\":\"$id\",\"requirement\":\"DISABLED\"}"
    fi
  done

# Second factor (ADR 0026, OQ-RO2 default): a WebAuthn security key or an
# OTP app; either reaches level 2 (acr "mfa", step-up). Someone with a
# registered key is asked for the key; everyone else gets the OTP form,
# which also starts OTP enrolment for staff without one. Keys are added
# in the account console (Signing in). This converges new and existing
# realms (loop-realm.json has the original OTP-only level 2).
L2="authentication/flows/loop%20level%202/executions"
ex() { "$KC" get "$1" "${CFG[@]}" -r loop --fields id,displayName,level --format csv --noquotes; }
if ! ex "$L2" | grep -q ',loop security key,0$'; then
  ex "$L2" | while IFS=, read -r id name level; do
    if [ "$level:$name" = "0:OTP Form" ]; then "$KC" delete "authentication/executions/$id" "${CFG[@]}" -r loop; fi
  done
  for sf in "loop security key" "loop otp"; do
    "$KC" create "$L2/flow" "${CFG[@]}" -r loop -s alias="$sf" -s type=basic-flow -s description="Second factor" >/dev/null
  done
  SK="authentication/flows/loop%20security%20key/executions"
  OT="authentication/flows/loop%20otp/executions"
  "$KC" create "$SK/execution" "${CFG[@]}" -r loop -s provider=conditional-user-configured >/dev/null
  "$KC" create "$SK/execution" "${CFG[@]}" -r loop -s provider=webauthn-authenticator >/dev/null
  "$KC" create "$OT/execution" "${CFG[@]}" -r loop -s provider=conditional-credential >/dev/null
  "$KC" create "$OT/execution" "${CFG[@]}" -r loop -s provider=auth-otp-form >/dev/null
  cid=$(ex "$OT" | grep ',Condition - credential,' | cut -d, -f1)
  # OTP only when no security key was used in this sign-in.
  "$KC" create "authentication/executions/$cid/config" "${CFG[@]}" -r loop -s alias=loop-no-security-key \
    -s config.credentials=webauthn -s config.included=false >/dev/null
fi
ex "$L2" | while IFS=, read -r id name level; do
  case "$level:$name" in
    "0:loop security key") req=CONDITIONAL p=20 ;;
    "0:loop otp") req=CONDITIONAL p=30 ;;
    "1:Condition - user configured" | "1:Condition - credential") req=REQUIRED p=10 ;;
    "1:WebAuthn Authenticator" | "1:OTP Form") req=REQUIRED p=20 ;;
    *) continue ;;
  esac
  "$KC" update "$L2" "${CFG[@]}" -r loop -b "{\"id\":\"$id\",\"requirement\":\"$req\",\"priority\":$p}"
done
"$KC" update realms/loop "${CFG[@]}" -s webAuthnPolicyRpEntityName=Loop -s webAuthnPolicyUserVerificationRequirement=preferred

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

# "Continue with Google" (decision D4, ADR 0053): a Google identity
# provider when an OAuth client is configured (secrets google-client-id and
# google-client-secret, from Google Cloud console, redirect URI
# <issuer>/broker/google/endpoint). The apps send kc_idp_hint=google.
# Google verifies the address, so Keycloak trusts it and links an existing
# account with the same email after the person signs in to it once.
if [ -s "$S/google-client-id" ] && [ -s "$S/google-client-secret" ]; then
  idp="{\"alias\":\"google\",\"providerId\":\"google\",\"enabled\":true,\"trustEmail\":true,\"storeToken\":false,\"firstBrokerLoginFlowAlias\":\"first broker login\",\"config\":{\"clientId\":\"$(cat "$S/google-client-id")\",\"clientSecret\":\"$(cat "$S/google-client-secret")\",\"defaultScope\":\"openid email profile\",\"syncMode\":\"IMPORT\",\"hideOnLoginPage\":\"false\"}}"
  if "$KC" get identity-provider/instances/google "${CFG[@]}" -r loop >/dev/null 2>&1; then
    "$KC" update identity-provider/instances/google "${CFG[@]}" -r loop -b "$idp"
  else
    "$KC" create identity-provider/instances "${CFG[@]}" -r loop -b "$idp"
  fi
fi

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
