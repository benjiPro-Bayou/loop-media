#!/bin/sh
# One-shot job: creates the buckets and a user per service, each limited to
# what it needs (ADR 0015 for the media buckets).
#   quarantine  uploads, unscanned            core-api (presign), media-worker (read, delete)
#   media       HLS and thumbnails            media-worker (write); anyone may GET objects, not list
#   originals   clean originals               media-worker (write, delete)
#   restricted  infected or unreadable files  media-worker (write)
set -eu
S=/run/secrets
export MC_CONFIG_DIR=/tmp/mc
i=0
until mc alias set loop http://minio:9000 "$(cat $S/root-user)" "$(cat $S/root-password)" >/dev/null 2>&1; do
  i=$((i + 1)); [ "$i" -lt 60 ] || { echo "minio not reachable" >&2; exit 1; }
  sleep 1
done
for b in quarantine media originals restricted; do mc mb --ignore-existing "loop/$b"; done
# Retention (ADR 0015, OQ-M4 default): unscanned uploads and infected or
# unreadable files expire after 30 days. Originals and HLS stay while the
# video exists.
# Importing replaces the bucket's lifecycle, so a rerun is harmless.
for b in quarantine restricted; do mc ilm import "loop/$b" </etc/minio-init/expire-30d.json >/dev/null; done
mc anonymous set-json /etc/minio-init/media-public-read.json loop/media
mc admin policy create loop core-api /etc/minio-init/core-api-policy.json
mc admin user add loop core-api "$(cat $S/core-api-secret-key)" >/dev/null
mc admin policy attach loop core-api --user core-api >/dev/null 2>&1 || true
mc admin policy entities loop --user core-api | grep -q core-api
mc admin policy create loop media-worker /etc/minio-init/media-worker-policy.json
mc admin user add loop media-worker "$(cat $S/media-worker-secret-key)" >/dev/null
mc admin policy attach loop media-worker --user media-worker >/dev/null 2>&1 || true
mc admin policy entities loop --user media-worker | grep -q media-worker
echo "minio ready"
