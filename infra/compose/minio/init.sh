#!/bin/sh
# One-shot job: creates the upload bucket and a core-api user limited to it.
set -eu
S=/run/secrets
export MC_CONFIG_DIR=/tmp/mc
i=0
until mc alias set loop http://minio:9000 "$(cat $S/root-user)" "$(cat $S/root-password)" >/dev/null 2>&1; do
  i=$((i + 1)); [ "$i" -lt 60 ] || { echo "minio not reachable" >&2; exit 1; }
  sleep 1
done
mc mb --ignore-existing loop/quarantine
mc admin policy create loop core-api /etc/minio-init/core-api-policy.json
mc admin user add loop core-api "$(cat $S/core-api-secret-key)" >/dev/null
mc admin policy attach loop core-api --user core-api >/dev/null 2>&1 || true
mc admin policy entities loop --user core-api | grep -q core-api
echo "minio ready"
