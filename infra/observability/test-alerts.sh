#!/usr/bin/env bash
# Checks the Prometheus config and unit-tests every alert rule with promtool
# (from the same image the stack runs). Exits non-zero on any failure.
set -euo pipefail
cd "$(dirname "$0")/prometheus"
IMAGE=$(grep -m1 'image: prom/prometheus' ../../../compose.dev.yml | awk '{print $2}')
run() { docker run --rm -v "$PWD:/etc/prometheus:ro" -w /etc/prometheus --entrypoint /bin/promtool "$IMAGE" "$@"; }
run check config /etc/prometheus/prometheus.yml
run test rules alerts.test.yml
