#!/bin/bash
# Development only (run by infra/compose/seed.sh): creates sample creator
# accounts without staff roles. They share the development creator's
# password from Vault, so no new secret is made. Prints "username id" for
# the sample users and the existing finance and admin users.
set -euo pipefail
KC="/opt/keycloak/bin/kcadm.sh"
CFG=(--config /tmp/kcadm.config)
S=/run/secrets
"$KC" config credentials "${CFG[@]}" --server http://keycloak:8080/auth --realm master \
  --user admin --password "$(cat "$S/admin-password")" >/dev/null

idof() { "$KC" get users "${CFG[@]}" -r loop -q "username=$1" -q exact=true --fields id --format csv --noquotes; }

sample() { # username first last
  local id
  id=$(idof "$1")
  if [ -z "$id" ]; then
    "$KC" create users "${CFG[@]}" -r loop -s "username=$1" -s enabled=true \
      -s "email=$1@loop.test" -s emailVerified=true -s "firstName=$2" -s "lastName=$3" >/dev/null
    id=$(idof "$1")
  fi
  "$KC" set-password "${CFG[@]}" -r loop --userid "$id" --new-password "$(cat "$S/creator-password")"
  "$KC" update "users/$id" "${CFG[@]}" -r loop -s 'attributes.birthdate=["1992-03-14"]' -s 'attributes.country=["US"]'
  echo "$1 $id"
}
sample maya.okafor Maya Okafor
sample leo.martins Leo Martins
sample ana.silva Ana Silva
sample kenji.watanabe Kenji Watanabe
for u in creator finance finance-approver admin; do echo "$u $(idof "$u")"; done
