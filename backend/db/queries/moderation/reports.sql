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

-- name: GetReport :one
SELECT * FROM moderation.reports WHERE id = sqlc.arg(id);

-- name: ListReportsByTarget :many
SELECT * FROM moderation.reports
WHERE target_id = sqlc.arg(target_id)
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (created_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: ReportTotals :one
SELECT
  count(*) FILTER (WHERE status = 'open')::bigint                                        AS open,
  count(*) FILTER (WHERE status = 'open' AND created_at < sqlc.arg(sla_cutoff))::bigint   AS breaching,
  count(*) FILTER (WHERE created_at >= sqlc.arg(since))::bigint                          AS received,
  count(*) FILTER (WHERE decided_at >= sqlc.arg(since))::bigint                          AS decided,
  -- -1 when nothing was decided in the window.
  coalesce(percentile_cont(0.5) WITHIN GROUP (ORDER BY extract(epoch FROM decided_at - created_at))
     FILTER (WHERE decided_at >= sqlc.arg(since)), -1)::float8                           AS median_seconds
FROM moderation.reports
WHERE status = 'open' OR created_at >= sqlc.arg(since) OR decided_at >= sqlc.arg(since);

-- name: OpenReportsByReason :many
SELECT reason, count(*)::bigint AS n
FROM moderation.reports
WHERE status = 'open'
GROUP BY reason
ORDER BY n DESC, reason
LIMIT 10;

-- name: ReportsReceivedHourly :many
SELECT date_trunc('hour', created_at)::timestamptz AS hour, count(*)::bigint AS n
FROM moderation.reports
WHERE created_at >= sqlc.arg(since)
GROUP BY 1;

-- name: ReportsDecidedHourly :many
SELECT date_trunc('hour', decided_at)::timestamptz AS hour, count(*)::bigint AS n
FROM moderation.reports
WHERE decided_at >= sqlc.arg(since)
GROUP BY 1;

-- name: RecentReporters :one
-- Distinct people (not the safety filter) with an open report on a target
-- made since since_at, and how many of them chose a severe reason.
SELECT count(DISTINCT reporter_id)::bigint AS reporters,
       count(DISTINCT reporter_id) FILTER (WHERE reason = ANY(sqlc.arg(severe)::text[]))::bigint AS severe
FROM moderation.reports
WHERE target_type = sqlc.arg(target_type) AND target_id = sqlc.arg(target_id) AND status = 'open'
  AND reporter_id <> sqlc.arg(system_reporter) AND created_at > sqlc.arg(since_at)::timestamptz;

-- name: SystemReportCleared :one
-- Whether a moderator already cleared a system report with this reason.
SELECT EXISTS (
    SELECT 1 FROM moderation.reports
    WHERE reporter_id = sqlc.arg(system_reporter) AND target_type = sqlc.arg(target_type) AND target_id = sqlc.arg(target_id)
      AND reason = sqlc.arg(reason) AND status = 'no_violation'
);
