-- name: InsertReport :one
INSERT INTO moderation.reports (id, reporter_id, target_type, target_id, reason, sub_reason, details, at_ms)
VALUES (sqlc.arg(id), sqlc.arg(reporter_id), sqlc.arg(target_type), sqlc.arg(target_id), sqlc.arg(reason),
        sqlc.arg(sub_reason), sqlc.arg(details), sqlc.narg(at_ms))
ON CONFLICT (reporter_id, target_type, target_id) WHERE status = 'open' DO NOTHING
RETURNING *;

-- name: OpenReportFor :one
SELECT * FROM moderation.reports
WHERE reporter_id = sqlc.arg(reporter_id) AND target_type = sqlc.arg(target_type)
  AND target_id = sqlc.arg(target_id) AND status = 'open';

-- name: ListReportsByReporter :many
SELECT * FROM moderation.reports
WHERE reporter_id = sqlc.arg(reporter_id)
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (created_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: ListReportsByStatus :many
SELECT * FROM moderation.reports
WHERE status = sqlc.arg(status)
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (created_at, id) > (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at, id
LIMIT sqlc.arg(row_limit);

-- name: GetReportForUpdate :one
SELECT * FROM moderation.reports WHERE id = sqlc.arg(id) FOR UPDATE;

-- name: DecideReport :one
UPDATE moderation.reports
SET status = sqlc.arg(status), decided_by = sqlc.arg(decided_by), decision_note = sqlc.arg(decision_note), decided_at = now()
WHERE id = sqlc.arg(id)
RETURNING *;
