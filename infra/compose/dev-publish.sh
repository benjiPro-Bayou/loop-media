#!/usr/bin/env bash
# Development only: marks uploaded videos as published without the media
# pipeline (for a stack started without media-worker; normally media-worker
# publishes them, ADR 0015). Originally it stood in for the
# moderation and transcoding pipeline that arrives in sprint S7, so the
# feed and comments can be exercised locally. It also writes the
# video.published event (as content.Publish does) so search indexes the
# videos. Never part of a deployment.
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
  -c "WITH v AS (
        UPDATE content.videos SET state = 'published', published_at = now() WHERE $where
        RETURNING id, creator_id, caption, published_at
      ), e AS (
        INSERT INTO platform.outbox (id, subject, payload, created_at)
        SELECT gen_random_uuid(), 'video.published',
               jsonb_build_object('video_id', id, 'creator_id', creator_id, 'caption', caption, 'published_at', published_at),
               now()
        FROM v
      )
      SELECT id FROM v"
