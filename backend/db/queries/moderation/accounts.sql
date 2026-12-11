-- name: InsertAccountAction :one
INSERT INTO moderation.account_actions (id, user_id, action, reason, note, until, actor_id)
VALUES (sqlc.arg(id), sqlc.arg(user_id), sqlc.arg(action), sqlc.arg(reason), sqlc.arg(note), sqlc.narg(until), sqlc.arg(actor_id))
RETURNING *;

-- name: UpsertStanding :exec
INSERT INTO moderation.account_standing (user_id, status, reason, until, action_id, updated_at)
VALUES (sqlc.arg(user_id), sqlc.arg(status), sqlc.arg(reason), sqlc.narg(until), sqlc.arg(action_id), now())
ON CONFLICT (user_id) DO UPDATE
SET status = EXCLUDED.status, reason = EXCLUDED.reason, until = EXCLUDED.until,
    action_id = EXCLUDED.action_id, updated_at = EXCLUDED.updated_at;

-- name: DeleteStanding :exec
DELETE FROM moderation.account_standing WHERE user_id = sqlc.arg(user_id);

-- name: GetStanding :one
-- The standing in force at `now` (an expired one counts as none).
SELECT * FROM moderation.account_standing
WHERE user_id = sqlc.arg(user_id) AND (until IS NULL OR until > sqlc.arg(now)::timestamptz);

-- name: ListAccountActions :many
SELECT * FROM moderation.account_actions
WHERE user_id = sqlc.arg(user_id)
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: CountStrikesSince :one
SELECT count(*) FROM moderation.account_actions
WHERE user_id = sqlc.arg(user_id) AND action = 'strike' AND voided_at IS NULL
  AND created_at > sqlc.arg(since)::timestamptz;

-- name: VoidAccountAction :exec
UPDATE moderation.account_actions SET voided_at = now()
WHERE id = sqlc.arg(id) AND voided_at IS NULL;

-- name: ListStandingByStatus :many
SELECT * FROM moderation.account_standing
WHERE status = sqlc.arg(status) AND (until IS NULL OR until > sqlc.arg(now)::timestamptz)
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (updated_at, user_id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY updated_at DESC, user_id DESC
LIMIT sqlc.arg(row_limit);

-- name: CountStandingByStatus :many
SELECT status, count(*) AS n FROM moderation.account_standing
WHERE until IS NULL OR until > sqlc.arg(now)::timestamptz
GROUP BY status;

-- name: CountReportsOnTarget :one
SELECT count(*) AS total, count(*) FILTER (WHERE status = 'open') AS open
FROM moderation.reports WHERE target_id = sqlc.arg(target_id);

-- name: CountReportsOnTargets :many
SELECT target_id, count(*) AS n FROM moderation.reports
WHERE target_id = ANY(sqlc.arg(target_ids)::uuid[])
GROUP BY target_id;

-- name: CountOpenReportsOnTargets :many
SELECT target_id, count(*) AS n FROM moderation.reports
WHERE target_id = ANY(sqlc.arg(target_ids)::uuid[]) AND status = 'open'
GROUP BY target_id;
