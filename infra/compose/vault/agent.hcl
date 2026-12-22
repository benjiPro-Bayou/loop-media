# Vault agent for local development. It logs in with AppRole and renders
# every secret file the stack reads into the "secrets" volume, one folder
# per service. Each service mounts only its own folder, read-only. Nothing
# secret is put in compose.dev.yml, an image or an environment variable.
#
# In production each workload has its own agent (Vault agent injector on
# RKE2) and a policy for its own paths only.

vault {
  address = "http://vault:8200"
}

auto_auth {
  method "approle" {
    config = {
      role_id_file_path                   = "/agent-auth/role-id"
      secret_id_file_path                 = "/agent-auth/secret-id"
      remove_secret_id_file_after_reading = false
    }
  }
}

template_config {
  exit_on_retry_failure = true
}

template {
  destination = "/secrets/postgres/superuser-password"
  perms       = "0444"
  contents    = "{{ with secret \"secret/data/loop/postgres\" }}{{ .Data.data.superuser }}{{ end }}"
}

template {
  destination = "/secrets/postgres/migrator-password"
  perms       = "0444"
  contents    = "{{ with secret \"secret/data/loop/postgres\" }}{{ .Data.data.migrator }}{{ end }}"
}

template {
  destination = "/secrets/postgres/app-password"
  perms       = "0444"
  contents    = "{{ with secret \"secret/data/loop/postgres\" }}{{ .Data.data.app }}{{ end }}"
}

template {
  destination = "/secrets/migrate/db-dsn"
  perms       = "0444"
  contents    = "postgres://loop_migrator:{{ with secret \"secret/data/loop/postgres\" }}{{ .Data.data.migrator }}{{ end }}@postgres:5432/loop?sslmode=disable"
}

template {
  destination = "/secrets/core-api/db-dsn"
  perms       = "0444"
  contents    = "postgres://loop_app:{{ with secret \"secret/data/loop/postgres\" }}{{ .Data.data.app }}{{ end }}@postgres:5432/loop?sslmode=disable"
}

template {
  destination = "/secrets/core-api/s3-access-key"
  perms       = "0444"
  contents    = "core-api"
}

template {
  destination = "/secrets/core-api/s3-secret-key"
  perms       = "0444"
  contents    = "{{ with secret \"secret/data/loop/minio\" }}{{ .Data.data.core_api_secret_key }}{{ end }}"
}

template {
  destination = "/secrets/media-worker/nats-password"
  perms       = "0444"
  contents    = "{{ with secret \"secret/data/loop/nats-media-worker\" }}{{ .Data.data.password }}{{ end }}"
}

# Development hash list (ADR 0054): one test entry, the MD5 of
# infra/compose/testdata/hash-match-test.mp4 (a test pattern), so testers
# can see a match open a safety case. Production renders the hotline list
# from Vault instead (vault.hashListPath).
template {
  destination = "/secrets/media-worker/hash-list.txt"
  perms       = "0444"
  contents    = "# Loop development hash list\nmd5 be2dbd2361903d43796b3ae2bd030dc6 dev-test\n"
}

template {
  destination = "/secrets/media-worker/s3-access-key"
  perms       = "0444"
  contents    = "media-worker"
}

template {
  destination = "/secrets/media-worker/s3-secret-key"
  perms       = "0444"
  contents    = "{{ with secret \"secret/data/loop/minio-media-worker\" }}{{ .Data.data.secret_key }}{{ end }}"
}

template {
  destination = "/secrets/minio-init/media-worker-secret-key"
  perms       = "0444"
  contents    = "{{ with secret \"secret/data/loop/minio-media-worker\" }}{{ .Data.data.secret_key }}{{ end }}"
}

template {
  destination = "/secrets/core-api/redis-password"
  perms       = "0444"
  contents    = "{{ with secret \"secret/data/loop/redis\" }}{{ .Data.data.core_api }}{{ end }}"
}

# One certificate request writes the Redis key pair and CA together (a
# separate pkiCert call per file would issue different certificates). The
# destination keeps the whole bundle (root only) so a restart reuses it.
template {
  destination = "/secrets/.pki/redis.issued"
  perms       = "0400"
  contents    = "{{ with pkiCert \"pki/issue/internal\" \"common_name=redis\" \"ttl=720h\" }}{{ .Cert | writeToFile \"/secrets/redis/tls.crt\" \"\" \"\" \"0644\" }}{{ .Key | writeToFile \"/secrets/redis/tls.key\" \"\" \"\" \"0644\" }}{{ .CA | writeToFile \"/secrets/redis/ca.crt\" \"\" \"\" \"0644\" }}{{ .CA | writeToFile \"/secrets/core-api/redis-ca.crt\" \"\" \"\" \"0644\" }}{{ .Key }}{{ .Cert }}{{ .CA }}{{ end }}"
}

# Development RTMPS endpoint (ADR 0020): TLS in front of OvenMediaEngine's
# RTMP port. Production ends TLS at the TCP load balancer instead.
template {
  destination = "/secrets/.pki/live-tls.issued"
  perms       = "0400"
  contents    = "{{ with pkiCert \"pki/issue/internal\" \"common_name=localhost\" \"alt_names=live-tls\" \"ttl=720h\" }}{{ .Cert | writeToFile \"/secrets/live-tls/tls.crt\" \"\" \"\" \"0644\" }}{{ .Key | writeToFile \"/secrets/live-tls/tls.key\" \"\" \"\" \"0644\" }}{{ .CA | writeToFile \"/secrets/live-tls/ca.crt\" \"\" \"\" \"0644\" }}{{ .Key }}{{ .Cert }}{{ .CA }}{{ end }}"
}

# Development mail relay (ADR 0030): Mailpit with STARTTLS and a login.
template {
  destination = "/secrets/.pki/mailpit.issued"
  perms       = "0400"
  contents    = "{{ with pkiCert \"pki/issue/internal\" \"common_name=mailpit\" \"ttl=720h\" }}{{ .Cert | writeToFile \"/secrets/mailpit/tls.crt\" \"\" \"\" \"0644\" }}{{ .Key | writeToFile \"/secrets/mailpit/tls.key\" \"\" \"\" \"0644\" }}{{ .CA | writeToFile \"/secrets/core-api/smtp-ca.crt\" \"\" \"\" \"0644\" }}{{ .CA | writeToFile \"/secrets/alertmanager/ca.crt\" \"\" \"\" \"0644\" }}{{ .CA | writeToFile \"/secrets/keycloak/smtp-ca.crt\" \"\" \"\" \"0644\" }}{{ .Key }}{{ .Cert }}{{ .CA }}{{ end }}"
}

template {
  destination = "/secrets/mailpit/auth"
  perms       = "0444"
  contents    = "{{ with secret \"secret/data/loop/smtp\" }}{{ .Data.data.user }}:{{ .Data.data.password }}{{ end }}"
}

# Keycloak's own emails: the "Forgot password?" link (ADR 0061).
template {
  destination = "/secrets/keycloak-init/smtp-password"
  perms       = "0444"
  contents    = "{{ with secret \"secret/data/loop/smtp\" }}{{ .Data.data.password }}{{ end }}"
}

template {
  destination = "/secrets/core-api/smtp-password"
  perms       = "0444"
  contents    = "{{ with secret \"secret/data/loop/smtp\" }}{{ .Data.data.password }}{{ end }}"
}

template {
  source      = "/etc/vault-agent/alertmanager/alertmanager.yml.ctmpl"
  destination = "/secrets/alertmanager/alertmanager.yml"
  perms       = "0444"
}

# Push (ADR 0031): the test service account for the dev-fcm stand-in. The
# token_uri points at dev-fcm, so no request reaches Google.
template {
  destination = "/secrets/core-api/fcm-credentials.json"
  perms       = "0444"
  contents    = "{{ with secret \"secret/data/loop/fcm-dev\" }}{\"type\":\"service_account\",\"project_id\":\"loop-dev\",\"client_email\":\"loop-push@loop-dev.iam.example.test\",\"token_uri\":\"http://dev-fcm:4004/token\",\"private_key\":{{ .Data.data.data.private_key | toJSON }}}{{ end }}"
}

template {
  destination = "/secrets/dev-fcm/cert.pem"
  perms       = "0444"
  contents    = "{{ with secret \"secret/data/loop/fcm-dev\" }}{{ .Data.data.data.certificate }}{{ end }}"
}

template {
  destination = "/secrets/redis/users.acl"
  perms       = "0444"
  contents    = <<EOT
user default off
user core-api on >{{ with secret "secret/data/loop/redis" }}{{ .Data.data.core_api }}{{ end }} ~rl:* resetchannels -@all +@connection +@read +@write +@scripting -@dangerous
EOT
}

# NATS key pair and CA, issued together like Redis's.
template {
  destination = "/secrets/.pki/nats.issued"
  perms       = "0400"
  contents    = "{{ with pkiCert \"pki/issue/internal\" \"common_name=nats\" \"ttl=720h\" }}{{ .Cert | writeToFile \"/secrets/nats/tls.crt\" \"\" \"\" \"0644\" }}{{ .Key | writeToFile \"/secrets/nats/tls.key\" \"\" \"\" \"0644\" }}{{ .CA | writeToFile \"/secrets/core-api/nats-ca.crt\" \"\" \"\" \"0644\" }}{{ .CA | writeToFile \"/secrets/media-worker/nats-ca.crt\" \"\" \"\" \"0644\" }}{{ .Key }}{{ .Cert }}{{ .CA }}{{ end }}"
}

template {
  destination = "/secrets/core-api/nats-password"
  perms       = "0444"
  contents    = "{{ with secret \"secret/data/loop/nats\" }}{{ .Data.data.core_api }}{{ end }}"
}

template {
  destination = "/secrets/nats/nats.conf"
  perms       = "0444"
  contents    = <<EOT
port: 4222
http_port: 8222
tls {
  cert_file: /run/secrets/tls.crt
  key_file: /run/secrets/tls.key
}
jetstream {
  store_dir: /data
  max_file_store: 1G
}
authorization {
  users = [
    { user: "core-api", password: "{{ with secret "secret/data/loop/nats" }}{{ .Data.data.core_api }}{{ end }}" }
    # media-worker: consumes video.* and publishes media.* only (ADR 0015),
    # plus its own dead letters (ADR 0027).
    {
      user: "media-worker"
      password: "{{ with secret "secret/data/loop/nats-media-worker" }}{{ .Data.data.password }}{{ end }}"
      permissions: {
        publish: { allow: ["loop.media.>", "loop.deadletter.media-worker", "$JS.API.INFO", "$JS.API.STREAM.INFO.LOOP", "$JS.API.CONSUMER.CREATE.LOOP.>", "$JS.API.CONSUMER.INFO.LOOP.media-worker", "$JS.API.CONSUMER.MSG.NEXT.LOOP.media-worker", "$JS.ACK.LOOP.media-worker.>"] }
        subscribe: { allow: ["_INBOX.>"] }
      }
    }
  ]
}
EOT
}

template {
  destination = "/secrets/minio/root-user"
  perms       = "0444"
  contents    = "{{ with secret \"secret/data/loop/minio\" }}{{ .Data.data.root_user }}{{ end }}"
}

template {
  destination = "/secrets/minio/root-password"
  perms       = "0444"
  contents    = "{{ with secret \"secret/data/loop/minio\" }}{{ .Data.data.root_password }}{{ end }}"
}

template {
  destination = "/secrets/minio-init/root-user"
  perms       = "0444"
  contents    = "{{ with secret \"secret/data/loop/minio\" }}{{ .Data.data.root_user }}{{ end }}"
}

template {
  destination = "/secrets/minio-init/root-password"
  perms       = "0444"
  contents    = "{{ with secret \"secret/data/loop/minio\" }}{{ .Data.data.root_password }}{{ end }}"
}

template {
  destination = "/secrets/minio-init/core-api-secret-key"
  perms       = "0444"
  contents    = "{{ with secret \"secret/data/loop/minio\" }}{{ .Data.data.core_api_secret_key }}{{ end }}"
}

template {
  destination = "/secrets/keycloak/admin-password"
  perms       = "0444"
  contents    = "{{ with secret \"secret/data/loop/keycloak\" }}{{ .Data.data.admin_password }}{{ end }}"
}

template {
  destination = "/secrets/keycloak-init/admin-password"
  perms       = "0444"
  contents    = "{{ with secret \"secret/data/loop/keycloak\" }}{{ .Data.data.admin_password }}{{ end }}"
}

template {
  destination = "/secrets/keycloak-init/docs-proxy-client-secret"
  perms       = "0444"
  contents    = "{{ with secret \"secret/data/loop/keycloak\" }}{{ .Data.data.docs_proxy_client_secret }}{{ end }}"
}

template {
  destination = "/secrets/keycloak-init/creator-password"
  perms       = "0444"
  contents    = "{{ with secret \"secret/data/loop/dev-users\" }}{{ .Data.data.creator }}{{ end }}"
}

template {
  destination = "/secrets/keycloak-init/staff-password"
  perms       = "0444"
  contents    = "{{ with secret \"secret/data/loop/dev-users\" }}{{ .Data.data.staff }}{{ end }}"
}

template {
  destination = "/secrets/keycloak-init/finance-password"
  perms       = "0444"
  contents    = "{{ with secret \"secret/data/loop/dev-users\" }}{{ .Data.data.finance }}{{ end }}"
}

template {
  destination = "/secrets/keycloak-init/finance-approver-password"
  perms       = "0444"
  contents    = "{{ with secret \"secret/data/loop/dev-users-approver\" }}{{ .Data.data.finance_approver }}{{ end }}"
}

template {
  destination = "/secrets/keycloak-init/admin-user-password"
  perms       = "0444"
  contents    = "{{ with secret \"secret/data/loop/dev-users\" }}{{ .Data.data.admin }}{{ end }}"
}

template {
  destination = "/secrets/oauth2-proxy/client-secret"
  perms       = "0444"
  contents    = "{{ with secret \"secret/data/loop/keycloak\" }}{{ .Data.data.docs_proxy_client_secret }}{{ end }}"
}

template {
  destination = "/secrets/oauth2-proxy/cookie-secret"
  perms       = "0444"
  contents    = "{{ with secret \"secret/data/loop/oauth2-proxy\" }}{{ .Data.data.cookie_secret }}{{ end }}"
}

# Coins (ADR 0034): the fake payment provider's webhook key, for core-api
# (checks) and dev-pay (signs).
template {
  destination = "/secrets/core-api/payments-fake-secret"
  perms       = "0444"
  contents    = "{{ with secret \"secret/data/loop/payments-fake\" }}{{ .Data.data.webhook_secret }}{{ end }}"
}

template {
  destination = "/secrets/dev-pay/webhook-secret"
  perms       = "0444"
  contents    = "{{ with secret \"secret/data/loop/payments-fake\" }}{{ .Data.data.webhook_secret }}{{ end }}"
}

# Live streaming (ADR 0020). core-api checks OvenMediaEngine's admission
# webhook signature and calls its REST API to stop streams.
template {
  destination = "/secrets/core-api/live-webhook-secret"
  perms       = "0444"
  contents    = "{{ with secret \"secret/data/loop/live\" }}{{ .Data.data.webhook_secret }}{{ end }}"
}

template {
  destination = "/secrets/core-api/live-api-token"
  perms       = "0444"
  contents    = "{{ with secret \"secret/data/loop/live\" }}{{ .Data.data.api_token }}{{ end }}"
}

# Roles & access (ADR 0026): core-api changes staff roles through
# Keycloak's admin API with the core-api-directory service account.
template {
  destination = "/secrets/core-api/keycloak-directory-secret"
  perms       = "0444"
  contents    = "{{ with secret \"secret/data/loop/keycloak-directory\" }}{{ .Data.data.client_secret }}{{ end }}"
}

template {
  destination = "/secrets/keycloak-init/keycloak-directory-secret"
  perms       = "0444"
  contents    = "{{ with secret \"secret/data/loop/keycloak-directory\" }}{{ .Data.data.client_secret }}{{ end }}"
}

# OvenMediaEngine reads both keys from its own configuration file.
template {
  source      = "/etc/vault-agent/ome/Server.xml.ctmpl"
  destination = "/secrets/ome/Server.xml"
  perms       = "0444"
}

template {
  source      = "/etc/vault-agent/ome/Logger.xml"
  destination = "/secrets/ome/Logger.xml"
  perms       = "0444"
}
