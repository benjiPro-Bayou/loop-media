#!/usr/bin/env bash
# Creates Loop's buckets on Ceph RGW with the same rules as the MinIO dev
# stack (infra/compose/minio): quarantine and restricted/videos/ expire
# after 30 days (restricted/evidence/ is kept, ADR 0054); media/videos/,
# media/products/ and media/profiles/ are publicly readable; core-api and media-worker get
# only what they use. Run with the loop-admin keys from Rook's secret
# rook-ceph-object-user-loop-loop-admin:
#   AWS_ACCESS_KEY_ID=... AWS_SECRET_ACCESS_KEY=... ./buckets.sh https://rook-ceph-rgw-loop.rook-ceph.svc
set -euo pipefail
EP=${1:?RGW endpoint URL}
s3() { aws --endpoint-url "$EP" s3api "$@"; }
user() { echo "arn:aws:iam:::user/$1"; }

for b in quarantine media originals restricted; do
  s3 head-bucket --bucket "$b" 2>/dev/null || s3 create-bucket --bucket "$b"
done
for b in quarantine restricted; do
  s3 put-bucket-lifecycle-configuration --bucket "$b" --lifecycle-configuration \
    '{"Rules":[{"ID":"expire-30d","Status":"Enabled","Filter":{"Prefix":"videos/"},"Expiration":{"Days":30}}]}'
done

s3 put-bucket-policy --bucket quarantine --policy "$(cat <<JSON
{"Version":"2012-10-17","Statement":[
 {"Effect":"Allow","Principal":{"AWS":["$(user core-api)"]},"Action":["s3:GetBucketLocation","s3:ListBucket"],"Resource":["arn:aws:s3:::quarantine"]},
 {"Effect":"Allow","Principal":{"AWS":["$(user core-api)"]},"Action":["s3:GetObject","s3:PutObject"],"Resource":["arn:aws:s3:::quarantine/*"]},
 {"Effect":"Allow","Principal":{"AWS":["$(user media-worker)"]},"Action":["s3:GetObject","s3:DeleteObject"],"Resource":["arn:aws:s3:::quarantine/*"]}]}
JSON
)"
s3 put-bucket-policy --bucket media --policy "$(cat <<JSON
{"Version":"2012-10-17","Statement":[
 {"Effect":"Allow","Principal":{"AWS":["*"]},"Action":["s3:GetObject"],"Resource":["arn:aws:s3:::media/videos/*","arn:aws:s3:::media/products/*","arn:aws:s3:::media/profiles/*"]},
 {"Effect":"Allow","Principal":{"AWS":["$(user core-api)"]},"Action":["s3:PutObject","s3:DeleteObject"],"Resource":["arn:aws:s3:::media/products/*","arn:aws:s3:::media/profiles/*"]},
 {"Effect":"Allow","Principal":{"AWS":["$(user media-worker)"]},"Action":["s3:ListBucket"],"Resource":["arn:aws:s3:::media"]},
 {"Effect":"Allow","Principal":{"AWS":["$(user media-worker)"]},"Action":["s3:PutObject","s3:DeleteObject"],"Resource":["arn:aws:s3:::media/*"]},
 {"Effect":"Allow","Principal":{"AWS":["$(user media-worker)"]},"Action":["s3:GetObject"],"Resource":["arn:aws:s3:::media/removed/*"]}]}
JSON
)"
# media-worker also deletes originals, 30 days after their creator did (ADR 0062).
for b in originals restricted; do
  actions='"s3:PutObject"'
  if [ "$b" = originals ]; then actions='"s3:PutObject","s3:DeleteObject"'; fi
  s3 put-bucket-policy --bucket "$b" --policy "$(cat <<JSON
{"Version":"2012-10-17","Statement":[
 {"Effect":"Allow","Principal":{"AWS":["$(user media-worker)"]},"Action":[$actions],"Resource":["arn:aws:s3:::$b/*"]}]}
JSON
)"
done
echo "buckets ready"
