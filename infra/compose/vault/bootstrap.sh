#!/bin/sh
# One-shot job: initialise and unseal Vault, create the KV and PKI engines,
# generate every development secret once (random, never printed), and issue
# an AppRole login for the Vault agent. Safe to run on every start.
set -eu
export VAULT_ADDR=http://vault:8200
INIT=/vault-init/init.txt

# vault status exits 0 when unsealed, 2 when sealed, 1 when unreachable.
while :; do
  set +e; vault status >/dev/null 2>&1; rc=$?; set -e
  [ "$rc" -ne 1 ] && break
  sleep 1
done

if ! vault status -format=json | grep -q '"initialized": true'; then
  umask 077
  vault operator init -key-shares=1 -key-threshold=1 >"$INIT"
  echo "vault initialised"
fi
UNSEAL_KEY=$(awk '/Unseal Key 1:/ {print $4}' "$INIT")
VAULT_TOKEN=$(awk '/Initial Root Token:/ {print $4}' "$INIT")
export VAULT_TOKEN
vault status >/dev/null 2>&1 || vault operator unseal "$UNSEAL_KEY" >/dev/null
echo "vault unsealed"

if ! vault secrets list | grep -q '^secret/'; then
  vault secrets enable -path=secret kv-v2 >/dev/null
fi
if ! vault secrets list | grep -q '^pki/'; then
  vault secrets enable pki >/dev/null
  vault secrets tune -max-lease-ttl=87600h pki >/dev/null
  vault write -field=certificate pki/root/generate/internal \
    common_name="Loop development internal CA" ttl=87600h >/dev/null
fi
# Written on every start, so existing stacks pick up new names. live-tls and
# localhost: the development RTMPS endpoint (ADR 0020), which encoders on the
# host reach as localhost.
vault write pki/roles/internal allowed_domains="redis,nats,minio,live-tls,localhost,mailpit" \
  allow_bare_domains=true allow_subdomains=false allow_localhost=true max_ttl=720h >/dev/null

# 32 random letters and digits.
gen() { head -c 1024 /dev/urandom | tr -dc 'A-Za-z0-9' | head -c 32; }
# Write a secret only if it does not exist, so restarts keep the values.
once() {
  path=$1; shift
  vault kv get "secret/loop/$path" >/dev/null 2>&1 || vault kv put "secret/loop/$path" "$@" >/dev/null
}
once postgres     superuser="$(gen)" migrator="$(gen)" app="$(gen)"
once redis        core_api="$(gen)"
once nats         core_api="$(gen)"
once minio        root_user="loop-root" root_password="$(gen)" core_api_secret_key="$(gen)"
once keycloak     admin_password="$(gen)" docs_proxy_client_secret="$(gen)"
once oauth2-proxy cookie_secret="$(gen)"
once dev-users    creator="$(gen)" staff="$(gen)" finance="$(gen)" admin="$(gen)"
# A second finance user, so payouts can be approved by someone other than
# the requester (maker-checker). Separate path so existing stacks get it.
once dev-users-approver finance_approver="$(gen)"
# media-worker (ADR 0015): its own NATS and MinIO logins, in separate paths
# so existing stacks get them.
once nats-media-worker  password="$(gen)"
once minio-media-worker secret_key="$(gen)"
# Live streaming (ADR 0020): OvenMediaEngine's admission webhook signing key
# and its REST API token, shared with core-api.
once live               webhook_secret="$(gen)" api_token="$(gen)"
# Coins (ADR 0034): the fake payment provider's webhook signing key, shared
# by core-api and dev-pay. A real provider's keys replace it in production.
once payments-fake      webhook_secret="$(gen)"
# Roles & access (ADR 0026): core-api's Keycloak admin service account.
once keycloak-directory client_secret="$(gen)"
# Email (ADR 0030): a test login on the development mail relay (Mailpit,
# which delivers nothing). Production replaces these with the company relay.
once smtp host="mailpit:1025" user="loop-mail" password="$(gen)" from="Loop <no-reply@loop.test>"
# Push (ADR 0031): a test Google service account for the development FCM
# stand-in (dev-fcm). Its RSA key and certificate come from the PKI engine,
# stored as issued; vault-agent renders the service-account JSON for
# core-api and the certificate for dev-fcm. Production stores the real
# service-account JSON from Firebase instead.
vault write pki/roles/fcm-dev allowed_domains="loop-push-dev" allow_bare_domains=true \
  key_type=rsa key_bits=2048 max_ttl=43800h >/dev/null
if ! vault kv get secret/loop/fcm-dev >/dev/null 2>&1; then
  vault write -format=json pki/issue/fcm-dev common_name=loop-push-dev ttl=43800h \
    private_key_format=pkcs8 >/tmp/fcm-dev.json
  vault kv put secret/loop/fcm-dev @/tmp/fcm-dev.json >/dev/null
  rm -f /tmp/fcm-dev.json
fi
# Alerts (ADR 0029) reuse the same relay login.
vault kv get secret/loop/alerting >/dev/null 2>&1 || vault kv put secret/loop/alerting \
  smtp_host="mailpit:1025" smtp_user="loop-mail" smtp_password="$(vault kv get -field=password secret/loop/smtp)" \
  from="Loop alerts <alerts@loop.test>" oncall_email="oncall@loop.test" ca_file="/run/secrets/ca.crt" >/dev/null

if ! vault auth list | grep -q '^approle/'; then
  vault auth enable approle >/dev/null
fi
vault policy write vault-agent - >/dev/null <<'POLICY'
path "secret/data/loop/*" { capabilities = ["read"] }
path "pki/issue/internal" { capabilities = ["update"] }
POLICY
vault write auth/approle/role/vault-agent token_policies=vault-agent \
  token_ttl=1h token_max_ttl=24h secret_id_ttl=0 >/dev/null
umask 077
vault read -field=role_id auth/approle/role/vault-agent/role-id >/agent-auth/role-id
vault write -f -field=secret_id auth/approle/role/vault-agent/secret-id >/agent-auth/secret-id
echo "vault ready"
