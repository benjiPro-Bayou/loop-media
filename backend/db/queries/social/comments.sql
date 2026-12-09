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
