-- name: UpsertConversation :one
INSERT INTO messages.conversations (id, user_a, user_b)
VALUES (sqlc.arg(id), sqlc.arg(user_a), sqlc.arg(user_b))
ON CONFLICT (user_a, user_b) DO UPDATE SET user_a = EXCLUDED.user_a
RETURNING *;

-- name: GetConversation :one
SELECT * FROM messages.conversations WHERE id = sqlc.arg(id);

-- name: ListConversations :many
SELECT c.id, c.user_a, c.user_b, c.created_at, c.last_message_at,
       m.id AS last_id, m.sender_id AS last_sender_id, m.body AS last_body, m.created_at AS last_created_at, m.video_id AS last_video_id,
       r.last_read_at
-- Only conversations with at least one message are listed.
FROM messages.conversations c
JOIN (
    SELECT DISTINCT ON (x.conversation_id) x.id, x.conversation_id, x.sender_id, x.body, x.created_at, x.video_id
    FROM messages.messages x
    ORDER BY x.conversation_id, x.created_at DESC, x.id DESC
) m ON m.conversation_id = c.id
LEFT JOIN messages.reads r ON r.conversation_id = c.id AND r.user_id = sqlc.arg(user_id)::uuid
WHERE (c.user_a = sqlc.arg(user_id)::uuid OR c.user_b = sqlc.arg(user_id)::uuid)
  -- requests = true lists the conversations the caller has not accepted.
  AND EXISTS (SELECT 1 FROM messages.acceptances a WHERE a.conversation_id = c.id AND a.user_id = sqlc.arg(user_id)::uuid) <> sqlc.arg(requests)::boolean
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (c.last_message_at, c.id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY c.last_message_at DESC, c.id DESC
LIMIT sqlc.arg(row_limit);

-- name: InsertMessage :one
INSERT INTO messages.messages (id, conversation_id, sender_id, body, video_id)
VALUES (sqlc.arg(id), sqlc.arg(conversation_id), sqlc.arg(sender_id), sqlc.arg(body), sqlc.narg(video_id))
RETURNING *;

-- name: TouchConversation :exec
UPDATE messages.conversations SET last_message_at = sqlc.arg(at) WHERE id = sqlc.arg(id);

-- name: ListMessages :many
SELECT * FROM messages.messages
WHERE conversation_id = sqlc.arg(conversation_id)
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (created_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: MarkRead :exec
INSERT INTO messages.reads (conversation_id, user_id, last_read_at)
VALUES (sqlc.arg(conversation_id), sqlc.arg(user_id), now())
ON CONFLICT (conversation_id, user_id) DO UPDATE SET last_read_at = now();

-- name: Accept :exec
INSERT INTO messages.acceptances (conversation_id, user_id)
VALUES (sqlc.arg(conversation_id), sqlc.arg(user_id))
ON CONFLICT (conversation_id, user_id) DO NOTHING;

-- name: IsAccepted :one
SELECT EXISTS (SELECT 1 FROM messages.acceptances
               WHERE conversation_id = sqlc.arg(conversation_id) AND user_id = sqlc.arg(user_id));

