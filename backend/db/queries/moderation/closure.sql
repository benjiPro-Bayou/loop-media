-- name: SafetyHold :one
-- Evidence of a child-safety match is kept until the case is dismissed.
SELECT EXISTS (SELECT 1 FROM moderation.safety_cases WHERE creator_id = sqlc.arg(user_id) AND status <> 'dismissed');

-- name: EraseReportDetails :exec
UPDATE moderation.reports SET details = '' WHERE reporter_id = sqlc.arg(user_id);

-- name: ExportModeration :one
SELECT jsonb_build_object(
    'reports_made', (SELECT coalesce(jsonb_agg(jsonb_build_object('target_type', r.target_type, 'target_id', r.target_id, 'reason', r.reason, 'details', r.details, 'at', r.created_at) ORDER BY r.created_at), '[]')
                     FROM moderation.reports r WHERE r.reporter_id = sqlc.arg(user_id)),
    'appeals', (SELECT coalesce(jsonb_agg(jsonb_build_object('target_type', a.target_type, 'target_id', a.target_id, 'statement', a.statement, 'status', a.status, 'at', a.created_at) ORDER BY a.created_at), '[]')
                FROM moderation.appeals a WHERE a.appellant_id = sqlc.arg(user_id))
)::jsonb AS data;
