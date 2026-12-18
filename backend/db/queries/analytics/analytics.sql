-- name: RecordVideoView :exec
INSERT INTO analytics.video_views (video_id, creator_id, viewer_id, window_at, source, watched_ms)
VALUES (sqlc.arg(video_id), sqlc.arg(creator_id), sqlc.arg(viewer_id), sqlc.arg(window_at), sqlc.arg(source), sqlc.arg(watched_ms))
ON CONFLICT (video_id, viewer_id, window_at)
DO UPDATE SET watched_ms = GREATEST(analytics.video_views.watched_ms, EXCLUDED.watched_ms);

-- name: RecordProfileView :exec
INSERT INTO analytics.profile_views (profile_id, viewer_id, window_at)
VALUES (sqlc.arg(profile_id), sqlc.arg(viewer_id), sqlc.arg(window_at))
ON CONFLICT DO NOTHING;

-- name: RecordEngagement :exec
INSERT INTO analytics.engagements (event_id, creator_id, kind, video_id)
VALUES (sqlc.arg(event_id), sqlc.arg(creator_id), sqlc.arg(kind), sqlc.narg(video_id))
ON CONFLICT DO NOTHING;

-- name: Totals :one
-- Current period [from, to) and the one before it [prev, from).
SELECT
  (SELECT count(*) FROM analytics.video_views v WHERE v.creator_id = sqlc.arg(creator_id) AND v.viewed_at >= sqlc.arg(from_at) AND v.viewed_at < sqlc.arg(to_at))::bigint AS views,
  (SELECT count(*) FROM analytics.video_views v WHERE v.creator_id = sqlc.arg(creator_id) AND v.viewed_at >= sqlc.arg(prev_at) AND v.viewed_at < sqlc.arg(from_at))::bigint AS views_prev,
  (SELECT coalesce(avg(v.watched_ms), 0) FROM analytics.video_views v WHERE v.creator_id = sqlc.arg(creator_id) AND v.viewed_at >= sqlc.arg(from_at) AND v.viewed_at < sqlc.arg(to_at))::bigint AS avg_watch_ms,
  (SELECT count(*) FROM analytics.profile_views p WHERE p.profile_id = sqlc.arg(creator_id) AND p.viewed_at >= sqlc.arg(from_at) AND p.viewed_at < sqlc.arg(to_at))::bigint AS profile_views,
  (SELECT count(*) FROM analytics.profile_views p WHERE p.profile_id = sqlc.arg(creator_id) AND p.viewed_at >= sqlc.arg(prev_at) AND p.viewed_at < sqlc.arg(from_at))::bigint AS profile_views_prev,
  (SELECT count(*) FROM analytics.engagements e WHERE e.creator_id = sqlc.arg(creator_id) AND e.kind = 'like' AND e.at >= sqlc.arg(from_at) AND e.at < sqlc.arg(to_at))::bigint AS likes,
  (SELECT count(*) FROM analytics.engagements e WHERE e.creator_id = sqlc.arg(creator_id) AND e.kind = 'like' AND e.at >= sqlc.arg(prev_at) AND e.at < sqlc.arg(from_at))::bigint AS likes_prev,
  (SELECT count(*) FROM analytics.engagements e WHERE e.creator_id = sqlc.arg(creator_id) AND e.kind = 'comment' AND e.at >= sqlc.arg(from_at) AND e.at < sqlc.arg(to_at))::bigint AS comments,
  (SELECT count(*) FROM analytics.engagements e WHERE e.creator_id = sqlc.arg(creator_id) AND e.kind = 'comment' AND e.at >= sqlc.arg(prev_at) AND e.at < sqlc.arg(from_at))::bigint AS comments_prev,
  (SELECT count(*) FROM analytics.engagements e WHERE e.creator_id = sqlc.arg(creator_id) AND e.kind = 'follow' AND e.at >= sqlc.arg(from_at) AND e.at < sqlc.arg(to_at))::bigint AS follows,
  (SELECT count(*) FROM analytics.engagements e WHERE e.creator_id = sqlc.arg(creator_id) AND e.kind = 'follow' AND e.at >= sqlc.arg(prev_at) AND e.at < sqlc.arg(from_at))::bigint AS follows_prev;

-- name: DailyViews :many
SELECT (date_trunc('day', viewed_at AT TIME ZONE 'UTC'))::date AS day, count(*)::bigint AS n
FROM analytics.video_views
WHERE creator_id = sqlc.arg(creator_id) AND viewed_at >= sqlc.arg(from_at) AND viewed_at < sqlc.arg(to_at)
GROUP BY 1;

-- name: DailyEngagements :many
SELECT (date_trunc('day', at AT TIME ZONE 'UTC'))::date AS day, kind, count(*)::bigint AS n
FROM analytics.engagements
WHERE creator_id = sqlc.arg(creator_id) AND at >= sqlc.arg(from_at) AND at < sqlc.arg(to_at)
GROUP BY 1, 2;

-- name: ViewSources :many
SELECT source, count(*)::bigint AS n
FROM analytics.video_views
WHERE creator_id = sqlc.arg(creator_id) AND viewed_at >= sqlc.arg(from_at) AND viewed_at < sqlc.arg(to_at)
GROUP BY source
ORDER BY n DESC, source;

-- name: TopVideos :many
SELECT video_id, count(*)::bigint AS views, coalesce(avg(watched_ms), 0)::bigint AS avg_watch_ms
FROM analytics.video_views
WHERE creator_id = sqlc.arg(creator_id) AND viewed_at >= sqlc.arg(from_at) AND viewed_at < sqlc.arg(to_at)
GROUP BY video_id
ORDER BY views DESC, video_id
LIMIT sqlc.arg(row_limit);

-- name: PurgeViewsBefore :execrows
DELETE FROM analytics.video_views WHERE viewed_at < sqlc.arg(before_at);

-- name: PurgeProfileViewsBefore :execrows
DELETE FROM analytics.profile_views WHERE viewed_at < sqlc.arg(before_at);

-- name: ViewsByVideo :many
-- Views kept (the last 90 days) for each video, for the staff content list.
SELECT video_id, count(*) AS views FROM analytics.video_views
WHERE video_id = ANY(sqlc.arg(video_ids)::uuid[])
GROUP BY video_id;

-- name: ViewStatsAsOf :many
-- Views and watch time up to as_of, for the For You feed (ADR 0056).
SELECT video_id, count(*)::bigint AS views, coalesce(sum(watched_ms), 0)::bigint AS watched_ms
FROM analytics.video_views
WHERE video_id = ANY(sqlc.arg(video_ids)::uuid[]) AND viewed_at <= sqlc.arg(as_of)::timestamptz
GROUP BY video_id;

-- name: SeenBy :many
-- Videos a viewer watched in (since, as_of].
SELECT DISTINCT video_id FROM analytics.video_views
WHERE viewer_id = sqlc.arg(viewer_id)
  AND viewed_at > sqlc.arg(since_at)::timestamptz AND viewed_at <= sqlc.arg(as_of)::timestamptz;
