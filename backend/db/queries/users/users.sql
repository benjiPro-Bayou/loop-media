-- name: UpsertUser :one
INSERT INTO users.users (id, handle, display_name)
VALUES (sqlc.arg(id), sqlc.arg(handle), sqlc.arg(display_name))
ON CONFLICT (id) DO UPDATE SET id = EXCLUDED.id
RETURNING *;

-- name: HandleTaken :one
SELECT EXISTS (SELECT 1 FROM users.users WHERE handle = sqlc.arg(handle) AND id <> sqlc.arg(id));

-- name: GetUser :one
SELECT * FROM users.users WHERE id = sqlc.arg(id);
