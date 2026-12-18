-- name: InsertComment :one
INSERT INTO social.comments (id, video_id, author_id, body)
VALUES (sqlc.arg(id), sqlc.arg(video_id), sqlc.arg(author_id), sqlc.arg(body))
RETURNING *;

-- name: ListComments :many
SELECT * FROM social.comments
WHERE video_id = sqlc.arg(video_id)
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (created_at, id) > (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at, id
LIMIT sqlc.arg(row_limit);

-- name: GetComment :one
SELECT * FROM social.comments WHERE id = sqlc.arg(id);

-- name: RecentCommentCounts :one
-- Spam check (ADR 0057): an author's comments in the window, and how many
-- of them have this exact body.
SELECT count(*)::bigint AS total,
       count(*) FILTER (WHERE body = sqlc.arg(body))::bigint AS same
FROM social.comments
WHERE author_id = sqlc.arg(author_id) AND created_at > sqlc.arg(since_at)::timestamptz;
