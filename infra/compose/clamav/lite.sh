#!/bin/sh
# Laptop mode only (compose.local.yml): the real clamd with one signature,
# the EICAR test file, instead of the full database. The full database
# needs about 1.5 GB of memory; this needs a few MB. The upload pipeline
# behaves the same, but real malware is NOT detected.
set -eu
mkdir -p /tmp/clamav-db
printf 'Loop.Test.EICAR:0:*:%s\n' \
  "$(printf '%s' '$EICAR-STANDARD-ANTIVIRUS-TEST-FILE!$H+H*' | od -An -v -tx1 | tr -d ' \n')" >/tmp/clamav-db/loop.ndb
cat >/tmp/clamd.conf <<CONF
Foreground yes
LocalSocket /tmp/clamd.sock
TCPSocket 3310
DatabaseDirectory /tmp/clamav-db
StreamMaxLength 2100M
MaxFileSize 2100M
MaxScanSize 4000M
CONF
exec clamd --config-file=/tmp/clamd.conf
