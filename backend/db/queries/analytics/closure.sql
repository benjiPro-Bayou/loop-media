-- name: EraseVideoViews :exec
DELETE FROM analytics.video_views WHERE viewer_id = sqlc.arg(user_id) OR creator_id = sqlc.arg(user_id);

-- name: EraseProfileViews :exec
DELETE FROM analytics.profile_views WHERE viewer_id = sqlc.arg(user_id) OR profile_id = sqlc.arg(user_id);

-- name: EraseEngagements :exec
DELETE FROM analytics.engagements WHERE creator_id = sqlc.arg(user_id);

-- name: ExportViews :one
SELECT jsonb_build_object('watched', (
    SELECT coalesce(jsonb_agg(jsonb_build_object('video_id', v.video_id, 'at', v.viewed_at, 'watched_ms', v.watched_ms) ORDER BY v.viewed_at), '[]')
    FROM analytics.video_views v WHERE v.viewer_id = sqlc.arg(user_id)))::jsonb AS data;
