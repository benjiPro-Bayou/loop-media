-- name: InsertUser :many
-- No row back when the user already exists.
INSERT INTO users.users (id, handle, display_name)
VALUES (sqlc.arg(id), sqlc.arg(handle), sqlc.arg(display_name))
ON CONFLICT (id) DO NOTHING
RETURNING *;

-- name: HandleTaken :one
SELECT EXISTS (SELECT 1 FROM users.users WHERE handle = sqlc.arg(handle) AND id <> sqlc.arg(id));

-- name: GetUser :one
SELECT * FROM users.users WHERE id = sqlc.arg(id);

-- name: ListUsersAfter :many
-- Keyset walk over every profile, for "core-api search-reindex".
SELECT * FROM users.users WHERE id > sqlc.arg(after) ORDER BY id LIMIT sqlc.arg(lim);
