#!/usr/bin/env bash
# Development only: marks uploaded videos as published, standing in for the
# moderation and transcoding pipeline that arrives in sprint S7, so the
# feed and comments can be exercised locally. Never part of a deployment.
#   bash infra/compose/dev-publish.sh            # every uploaded video
#   bash infra/compose/dev-publish.sh <video-id> # one video
set -euo pipefail
where="state = 'uploaded'"
if [ $# -gt 0 ]; then
  [[ $1 =~ ^[0-9a-f-]{36}$ ]] || { echo "not a video id: $1" >&2; exit 2; }
  where="id = '$1' AND state = 'uploaded'"
fi
docker compose -f "${COMPOSE_FILE_PATH:-compose.dev.yml}" exec -T postgres \
  psql -v ON_ERROR_STOP=1 -U postgres -d loop -qtA \
  -c "UPDATE content.videos SET state = 'published', published_at = now() WHERE $where RETURNING id"
