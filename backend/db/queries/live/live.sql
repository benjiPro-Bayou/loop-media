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

-- name: InsertBattle :one
INSERT INTO live.battles (id, inviter_stream, invitee_stream, inviter_id, invitee_id, duration_s)
VALUES (sqlc.arg(id), sqlc.arg(inviter_stream), sqlc.arg(invitee_stream), sqlc.arg(inviter_id), sqlc.arg(invitee_id), sqlc.arg(duration_s))
RETURNING *;

-- name: OpenBattleForStream :one
-- The invited or active battle a stream is in, on either side.
SELECT * FROM live.battles
WHERE (inviter_stream = sqlc.arg(stream_id) OR invitee_stream = sqlc.arg(stream_id)) AND status IN ('invited', 'active')
ORDER BY created_at DESC
LIMIT 1;

-- name: LatestBattleForStream :one
SELECT * FROM live.battles
WHERE inviter_stream = sqlc.arg(stream_id) OR invitee_stream = sqlc.arg(stream_id)
ORDER BY created_at DESC
LIMIT 1;

-- name: GetBattleForUpdate :one
SELECT * FROM live.battles WHERE id = sqlc.arg(id) FOR UPDATE;

-- name: SetBattleStatus :one
UPDATE live.battles SET status = sqlc.arg(status),
    ended_at = CASE WHEN sqlc.arg(status)::text IN ('declined', 'cancelled', 'expired') THEN now() ELSE ended_at END
WHERE id = sqlc.arg(id) AND status = 'invited'
RETURNING *;

-- name: StartBattle :one
UPDATE live.battles SET status = 'active', started_at = sqlc.arg(now)::timestamptz,
    ends_at = sqlc.arg(now)::timestamptz + make_interval(secs => duration_s)
WHERE id = sqlc.arg(id) AND status = 'invited'
RETURNING *;

-- name: AddBattleScore :exec
-- Gifts to a stream during its active battle count for its side.
UPDATE live.battles SET
    inviter_score = inviter_score + CASE WHEN inviter_stream = sqlc.arg(stream_id) THEN sqlc.arg(coins)::bigint ELSE 0 END,
    invitee_score = invitee_score + CASE WHEN invitee_stream = sqlc.arg(stream_id) THEN sqlc.arg(coins)::bigint ELSE 0 END
WHERE status = 'active' AND ends_at > now()
  AND (inviter_stream = sqlc.arg(stream_id) OR invitee_stream = sqlc.arg(stream_id));

-- name: FinishBattles :many
-- Ends battles whose time is up or whose streams stopped being LIVE, and
-- lets unanswered invites expire.
WITH due AS (
    SELECT b.id FROM live.battles b
    JOIN live.streams a ON a.id = b.inviter_stream
    JOIN live.streams c ON c.id = b.invitee_stream
    WHERE (b.status = 'active' AND (b.ends_at <= sqlc.arg(now)::timestamptz OR a.status <> 'live' OR c.status <> 'live'))
       OR (b.status = 'invited' AND (b.created_at <= sqlc.arg(invite_before)::timestamptz OR a.status <> 'live' OR c.status <> 'live'))
    FOR UPDATE OF b SKIP LOCKED
)
UPDATE live.battles b SET
    status = CASE WHEN b.status = 'active' THEN 'ended' ELSE 'expired' END,
    winner = CASE WHEN b.status <> 'active' THEN NULL
                  WHEN b.inviter_score > b.invitee_score THEN 'inviter'
                  WHEN b.invitee_score > b.inviter_score THEN 'invitee'
                  ELSE 'draw' END,
    ended_at = sqlc.arg(now)::timestamptz
FROM due WHERE b.id = due.id
RETURNING b.*;
