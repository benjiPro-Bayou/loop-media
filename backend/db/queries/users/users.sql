-- name: InsertUser :many
-- No row back when the user already exists.
INSERT INTO users.users (id, handle, display_name)
VALUES (sqlc.arg(id), sqlc.arg(handle), sqlc.arg(display_name))
ON CONFLICT (id) DO NOTHING
RETURNING *;

-- name: HandleTaken :one
-- In use by someone else, or given up by them lately.
SELECT (EXISTS (SELECT 1 FROM users.users u WHERE u.handle = sqlc.arg(handle) AND u.id <> sqlc.arg(id))
    OR EXISTS (SELECT 1 FROM users.old_handles o WHERE o.handle = sqlc.arg(handle) AND o.user_id <> sqlc.arg(id) AND o.held_until > now()))::boolean;

-- name: GetUser :one
SELECT * FROM users.users WHERE id = sqlc.arg(id);

-- name: ListUsersAfter :many
-- Keyset walk over every profile, for "core-api search-reindex".
SELECT * FROM users.users WHERE id > sqlc.arg(after) ORDER BY id LIMIT sqlc.arg(lim);

-- name: SearchUsers :many
-- Staff directory: newest first; q matches the ID exactly or the handle or
-- display name as a substring (case-insensitive). Empty q lists everyone.
SELECT * FROM users.users
WHERE (sqlc.arg(q)::text = ''
       OR id::text = sqlc.arg(q)::text
       OR handle ILIKE '%' || sqlc.arg(q)::text || '%'
       OR display_name ILIKE '%' || sqlc.arg(q)::text || '%')
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (created_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: UpdateProfile :one
-- Changes the caller's display name, bio and link; a NULL argument keeps
-- the current value (clear_link removes the link).
UPDATE users.users
SET display_name = coalesce(sqlc.narg(display_name), display_name),
    bio          = coalesce(sqlc.narg(bio), bio),
    link         = CASE WHEN sqlc.arg(clear_link)::boolean THEN NULL ELSE coalesce(sqlc.narg(link), link) END
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: UsersByHandles :many
SELECT id, handle FROM users.users WHERE handle = ANY(sqlc.arg(handles)::text[]);

-- name: UsersByIDs :many
SELECT * FROM users.users WHERE id = ANY(sqlc.arg(ids)::uuid[]);

-- name: GetUserForUpdate :one
SELECT * FROM users.users WHERE id = sqlc.arg(id) FOR UPDATE;

-- name: SetHandle :one
UPDATE users.users SET handle = sqlc.arg(handle), handle_changed_at = sqlc.arg(at)::timestamptz
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: HoldHandle :exec
INSERT INTO users.old_handles (handle, user_id, held_until)
VALUES (sqlc.arg(handle), sqlc.arg(user_id), sqlc.arg(held_until))
ON CONFLICT (handle) DO UPDATE SET user_id = excluded.user_id, held_until = excluded.held_until;

-- name: SetPhoto :one
UPDATE users.users SET photo = sqlc.narg(photo) WHERE id = sqlc.arg(id) RETURNING *;
