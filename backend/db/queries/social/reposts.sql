-- name: Repost :exec
INSERT INTO social.reposts (user_id, video_id) VALUES (sqlc.arg(user_id), sqlc.arg(video_id))
ON CONFLICT DO NOTHING;

-- name: Unrepost :exec
DELETE FROM social.reposts WHERE user_id = sqlc.arg(user_id) AND video_id = sqlc.arg(video_id);

-- name: ListReposts :many
-- Videos a user reposted, latest first.
SELECT video_id AS id, created_at FROM social.reposts
WHERE user_id = sqlc.arg(user_id)
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (created_at, video_id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at DESC, video_id DESC
LIMIT sqlc.arg(row_limit);

-- name: EraseReposts :exec
DELETE FROM social.reposts WHERE user_id = sqlc.arg(user_id);

-- name: SetPostNotifications :execrows
-- No row when the caller does not follow them.
UPDATE social.follows SET notify_posts = sqlc.arg(notify)
WHERE follower_id = sqlc.arg(follower_id) AND followee_id = sqlc.arg(followee_id);

-- name: PostFollowers :many
-- Who asked to hear about a user's posts, and whether that user follows
-- them back.
SELECT f.follower_id, EXISTS (SELECT 1 FROM social.follows b WHERE b.follower_id = f.followee_id AND b.followee_id = f.follower_id) AS mutual
FROM social.follows f WHERE f.followee_id = sqlc.arg(followee_id) AND f.notify_posts;

-- name: SuggestedIDs :many
-- Whom a user's followers also follow, most shared first, without the
-- viewer, whom they follow already, and blocks.
SELECT o.followee_id AS id, count(*)::bigint AS shared
FROM (SELECT x.follower_id FROM social.follows x WHERE x.followee_id = sqlc.arg(user_id) ORDER BY x.created_at DESC LIMIT 500) f
JOIN social.follows o ON o.follower_id = f.follower_id
WHERE o.followee_id <> sqlc.arg(user_id) AND o.followee_id <> sqlc.arg(viewer_id)
  AND NOT EXISTS (SELECT 1 FROM social.follows m WHERE m.follower_id = sqlc.arg(viewer_id) AND m.followee_id = o.followee_id)
  AND NOT EXISTS (SELECT 1 FROM social.blocks b WHERE (b.blocker_id = sqlc.arg(viewer_id) AND b.blocked_id = o.followee_id)
                                                   OR (b.blocker_id = o.followee_id AND b.blocked_id = sqlc.arg(viewer_id)))
GROUP BY o.followee_id
ORDER BY shared DESC, o.followee_id
LIMIT sqlc.arg(row_limit);
