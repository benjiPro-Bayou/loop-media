#!/usr/bin/env bash
# Development only: resets a dev user's OTP enrolment (see
# keycloak/reset-otp.sh). Used by the portal end-to-end tests.
#   bash infra/compose/dev-reset-otp.sh finance
#   bash infra/compose/dev-reset-otp.sh creator --no-enrol
set -euo pipefail
docker compose -f "${COMPOSE_FILE_PATH:-compose.dev.yml}" run --rm -T --no-deps \
  --entrypoint /bin/bash keycloak-init /etc/keycloak-init/reset-otp.sh "$@"
