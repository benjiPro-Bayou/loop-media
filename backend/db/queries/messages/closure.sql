-- name: EraseMessages :exec
-- What a closed account sent (ADR 0066); the other person keeps their own.
DELETE FROM messages.messages WHERE sender_id = sqlc.arg(user_id);

-- name: EraseReads :exec
DELETE FROM messages.reads WHERE user_id = sqlc.arg(user_id);

-- name: EraseAcceptances :exec
DELETE FROM messages.acceptances WHERE user_id = sqlc.arg(user_id);

-- name: ExportMessages :one
SELECT jsonb_build_object('conversations', (
    SELECT coalesce(jsonb_agg(jsonb_build_object('with', CASE WHEN c.user_a = sqlc.arg(user_id) THEN c.user_b ELSE c.user_a END, 'started_at', c.created_at,
        'messages', (SELECT coalesce(jsonb_agg(jsonb_build_object('from', m.sender_id, 'body', m.body, 'video_id', m.video_id, 'at', m.created_at) ORDER BY m.created_at), '[]')
                     FROM messages.messages m WHERE m.conversation_id = c.id)) ORDER BY c.created_at), '[]')
    FROM messages.conversations c WHERE c.user_a = sqlc.arg(user_id) OR c.user_b = sqlc.arg(user_id)))::jsonb AS data;
