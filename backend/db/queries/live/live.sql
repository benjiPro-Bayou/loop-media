-- name: InsertStream :one
INSERT INTO live.streams (id, creator_id, title, topic, key_hash, followers_only)
VALUES (sqlc.arg(id), sqlc.arg(creator_id), sqlc.arg(title), sqlc.arg(topic), sqlc.arg(key_hash), sqlc.arg(followers_only))
RETURNING *;

-- name: GetStream :one
SELECT * FROM live.streams WHERE id = sqlc.arg(id);

-- name: GetStreamForUpdate :one
SELECT * FROM live.streams WHERE id = sqlc.arg(id) FOR UPDATE;

-- name: GetStreamByKeyForUpdate :one
SELECT * FROM live.streams WHERE key_hash = sqlc.arg(key_hash) FOR UPDATE;

-- name: OpenStreamByCreatorForUpdate :one
SELECT * FROM live.streams WHERE creator_id = sqlc.arg(creator_id) AND status IN ('created', 'live') FOR UPDATE;

-- name: StartStream :one
UPDATE live.streams SET status = 'live', started_at = coalesce(started_at, now()), disconnected_at = NULL
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: MarkDisconnected :one
UPDATE live.streams SET disconnected_at = coalesce(disconnected_at, now())
WHERE id = sqlc.arg(id) AND status = 'live'
RETURNING *;

-- name: EndDropped :many
UPDATE live.streams SET status = 'ended', ended_at = now()
WHERE status = 'live' AND disconnected_at < sqlc.arg(before)::timestamptz
RETURNING *;

-- name: EndStream :one
UPDATE live.streams SET status = sqlc.arg(status), ended_at = now(), stopped_by = sqlc.narg(stopped_by), stop_reason = sqlc.arg(stop_reason)
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: ListLiveStreams :many
SELECT * FROM live.streams
WHERE status = 'live'
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (started_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY started_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: SearchLiveStreams :many
-- Streams live now whose title or topic contains q (case-insensitive), or
-- whose creator is one of creator_ids (found by name in search).
SELECT * FROM live.streams
WHERE status = 'live'
  AND (title ILIKE '%' || sqlc.arg(q)::text || '%' OR topic ILIKE '%' || sqlc.arg(q)::text || '%'
       OR creator_id = ANY (sqlc.arg(creator_ids)::uuid[]))
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (started_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY started_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: ListCreatorStreams :many
SELECT * FROM live.streams
WHERE creator_id = sqlc.arg(creator_id)
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (created_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: TouchViewer :exec
INSERT INTO live.viewers (stream_id, user_id, seen_at) VALUES (sqlc.arg(stream_id), sqlc.arg(user_id), now())
ON CONFLICT (stream_id, user_id) DO UPDATE SET seen_at = now();

-- name: CountViewers :many
-- Viewers seen since the cutoff, per stream.
SELECT stream_id, count(*)::bigint AS n FROM live.viewers
WHERE stream_id = ANY(sqlc.arg(stream_ids)::uuid[]) AND seen_at > sqlc.arg(since)
GROUP BY stream_id;

-- name: RaisePeak :exec
UPDATE live.streams SET peak_viewers = greatest(peak_viewers, sqlc.arg(n)::integer) WHERE id = sqlc.arg(id);

-- name: InsertChat :one
INSERT INTO live.chat_messages (id, stream_id, author_id, body)
VALUES (sqlc.arg(id), sqlc.arg(stream_id), sqlc.arg(author_id), sqlc.arg(body))
RETURNING *;

-- name: CountRecentChat :one
SELECT count(*)::bigint FROM live.chat_messages
WHERE stream_id = sqlc.arg(stream_id) AND author_id = sqlc.arg(author_id) AND created_at > sqlc.arg(since);

-- name: ListChat :many
-- Oldest first after the cursor; without one, the latest messages.
SELECT * FROM (
  SELECT * FROM live.chat_messages c
  WHERE c.stream_id = sqlc.arg(stream_id)
    AND (sqlc.narg(after_at)::timestamptz IS NULL
         OR (c.created_at, c.id) > (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
  ORDER BY
    CASE WHEN sqlc.narg(after_at)::timestamptz IS NULL THEN c.created_at END DESC,
    CASE WHEN sqlc.narg(after_at)::timestamptz IS NULL THEN c.id END DESC,
    c.created_at, c.id
  LIMIT sqlc.arg(row_limit)
) m
ORDER BY m.created_at, m.id;

-- name: LiveMonitorCounts :one
SELECT
  count(*) FILTER (WHERE status = 'live')::bigint AS live,
  count(*) FILTER (WHERE status = 'stopped' AND ended_at >= sqlc.arg(since))::bigint AS stopped
FROM live.streams
WHERE status = 'live' OR (status = 'stopped' AND ended_at >= sqlc.arg(since));

-- name: ListRecentStops :many
SELECT * FROM live.streams
WHERE status = 'stopped' AND ended_at >= sqlc.arg(since)
ORDER BY ended_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: InsertGiftChat :one
INSERT INTO live.chat_messages (id, stream_id, author_id, body, gift_id, gift_name, gift_icon, gift_coins, gift_count)
VALUES (sqlc.arg(id), sqlc.arg(stream_id), sqlc.arg(author_id), sqlc.arg(body),
        sqlc.arg(gift_id), sqlc.arg(gift_name), sqlc.arg(gift_icon), sqlc.arg(gift_coins), sqlc.arg(gift_count))
RETURNING *;
