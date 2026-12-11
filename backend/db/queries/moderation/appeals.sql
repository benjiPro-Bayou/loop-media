-- name: UpsertVideoRemoval :exec
INSERT INTO moderation.video_removals (video_id, creator_id, reason, actor_id)
VALUES (sqlc.arg(video_id), sqlc.arg(creator_id), sqlc.arg(reason), sqlc.arg(actor_id))
ON CONFLICT (video_id) DO NOTHING;

-- name: SetRemovalStrike :exec
UPDATE moderation.video_removals SET strike_action_id = sqlc.arg(strike_action_id)
WHERE video_id = sqlc.arg(video_id);

-- name: DeleteVideoRemoval :exec
DELETE FROM moderation.video_removals WHERE video_id = sqlc.arg(video_id);

-- name: GetVideoRemoval :one
SELECT * FROM moderation.video_removals WHERE video_id = sqlc.arg(video_id);

-- name: ListVideoRemovalsByCreator :many
SELECT * FROM moderation.video_removals
WHERE creator_id = sqlc.arg(creator_id)
ORDER BY removed_at DESC
LIMIT sqlc.arg(row_limit);

-- name: GetLatestStandingAction :one
-- The action behind the standing in force.
SELECT a.* FROM moderation.account_standing s
JOIN moderation.account_actions a ON a.id = s.action_id
WHERE s.user_id = sqlc.arg(user_id);

-- name: InsertAppeal :many
-- No row back when an open appeal on the same target exists.
INSERT INTO moderation.appeals (id, appellant_id, target_type, target_id, original_action, original_reason, original_actor, statement)
VALUES (sqlc.arg(id), sqlc.arg(appellant_id), sqlc.arg(target_type), sqlc.arg(target_id), sqlc.arg(original_action),
        sqlc.arg(original_reason), sqlc.arg(original_actor), sqlc.arg(statement))
ON CONFLICT (appellant_id, target_type, target_id) WHERE status IN ('pending', 'escalated') DO NOTHING
RETURNING *;

-- name: OpenAppealFor :one
SELECT * FROM moderation.appeals
WHERE appellant_id = sqlc.arg(appellant_id) AND target_type = sqlc.arg(target_type) AND target_id = sqlc.arg(target_id)
  AND status IN ('pending', 'escalated');

-- name: ListAppealsByAppellant :many
SELECT * FROM moderation.appeals
WHERE appellant_id = sqlc.arg(appellant_id)
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: CountAppealsByAppellant :one
SELECT count(*) FROM moderation.appeals WHERE appellant_id = sqlc.arg(appellant_id);

-- name: ListAppealsByStatus :many
SELECT * FROM moderation.appeals
WHERE status = sqlc.arg(status)
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (created_at, id) > (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at, id
LIMIT sqlc.arg(row_limit);

-- name: ListAppealsByReviewer :many
SELECT * FROM moderation.appeals
WHERE reviewer_id = sqlc.arg(reviewer_id) AND decided_at IS NOT NULL
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (decided_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY decided_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: GetAppeal :one
SELECT * FROM moderation.appeals WHERE id = sqlc.arg(id);

-- name: GetAppealForUpdate :one
SELECT * FROM moderation.appeals WHERE id = sqlc.arg(id) FOR UPDATE;

-- name: DecideAppeal :one
UPDATE moderation.appeals
SET status = sqlc.arg(status), reviewer_id = sqlc.arg(reviewer_id), decision_note = sqlc.arg(decision_note),
    decided_at = CASE WHEN sqlc.arg(status)::text IN ('upheld', 'overturned') THEN now() ELSE NULL END
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: AppealStats :one
SELECT
  (SELECT count(*) FROM moderation.appeals WHERE status = 'pending') AS pending,
  (SELECT count(*) FROM moderation.appeals WHERE status = 'escalated') AS escalated,
  count(*) AS decided_30d,
  count(*) FILTER (WHERE status = 'overturned') AS overturned_30d,
  coalesce(percentile_cont(0.5) WITHIN GROUP (ORDER BY extract(epoch FROM decided_at - created_at)), 0)::float8 AS median_seconds_30d
FROM moderation.appeals
WHERE decided_at > sqlc.arg(since)::timestamptz;

-- name: DecidedAppealSince :one
-- Whether the appellant already had a final answer on this decision.
SELECT EXISTS (
  SELECT 1 FROM moderation.appeals
  WHERE appellant_id = sqlc.arg(appellant_id) AND target_type = sqlc.arg(target_type) AND target_id = sqlc.arg(target_id)
    AND status IN ('upheld', 'overturned') AND created_at >= sqlc.arg(since)::timestamptz
)::boolean AS decided;
