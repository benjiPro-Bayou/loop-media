#!/bin/sh
# Healthy once every file in agent-files.txt has been rendered.
while read -r f; do
  [ -s "/secrets/$f" ] || exit 1
done </etc/vault-agent/agent-files.txt
