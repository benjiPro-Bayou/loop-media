-- name: OnAir :one
SELECT EXISTS (SELECT 1 FROM live.streams WHERE creator_id = sqlc.arg(user_id) AND status = 'live');

-- name: EraseStreams :exec
UPDATE live.streams SET title = 'Deleted', topic = '' WHERE creator_id = sqlc.arg(user_id);

-- name: EraseChat :exec
DELETE FROM live.chat_messages WHERE author_id = sqlc.arg(user_id);

-- name: EraseViewers :exec
DELETE FROM live.viewers WHERE user_id = sqlc.arg(user_id);

-- name: ExportLive :one
SELECT jsonb_build_object(
    'streams', (SELECT coalesce(jsonb_agg(jsonb_build_object('id', s.id, 'title', s.title, 'topic', s.topic, 'started_at', s.started_at, 'ended_at', s.ended_at, 'peak_viewers', s.peak_viewers) ORDER BY s.created_at), '[]')
                FROM live.streams s WHERE s.creator_id = sqlc.arg(user_id)),
    'chat_messages', (SELECT coalesce(jsonb_agg(jsonb_build_object('stream_id', m.stream_id, 'body', m.body, 'at', m.created_at) ORDER BY m.created_at), '[]')
                FROM live.chat_messages m WHERE m.author_id = sqlc.arg(user_id))
)::jsonb AS data;
