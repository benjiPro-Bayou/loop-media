# Vault server for local development. Production runs Vault HA with TLS and
# auto-unseal (see infra/k8s). Here: file storage on a named volume, and
# plain HTTP on the private compose network only (no host port).
storage "file" {
  path = "/vault/file"
}

listener "tcp" {
  address     = "0.0.0.0:8200"
  tls_disable = true
}

api_addr      = "http://vault:8200"
disable_mlock = true
ui            = false
