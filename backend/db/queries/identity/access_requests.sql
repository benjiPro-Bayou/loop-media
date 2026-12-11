-- name: InsertAccessRequest :many
-- No row back when a pending request for the same user and role exists.
INSERT INTO identity.access_requests (id, user_id, username, role, reason, requested_by)
VALUES (sqlc.arg(id), sqlc.arg(user_id), sqlc.arg(username), sqlc.arg(role), sqlc.arg(reason), sqlc.arg(requested_by))
ON CONFLICT (user_id, role) WHERE status = 'pending' DO NOTHING
RETURNING *;

-- name: PendingAccessRequest :one
SELECT * FROM identity.access_requests WHERE user_id = sqlc.arg(user_id) AND role = sqlc.arg(role) AND status = 'pending';

-- name: GetAccessRequestForUpdate :one
SELECT * FROM identity.access_requests WHERE id = sqlc.arg(id) FOR UPDATE;

-- name: DecideAccessRequest :one
UPDATE identity.access_requests
SET status = sqlc.arg(status), decided_by = sqlc.arg(decided_by), decision_note = sqlc.arg(decision_note), decided_at = now()
WHERE id = sqlc.arg(id) AND status = 'pending'
RETURNING *;

-- name: ListAccessRequests :many
SELECT * FROM identity.access_requests
WHERE status = sqlc.arg(status)
  AND (sqlc.narg(after_at)::timestamptz IS NULL OR (created_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: CountPendingAccessRequests :one
SELECT count(*) FROM identity.access_requests WHERE status = 'pending';
