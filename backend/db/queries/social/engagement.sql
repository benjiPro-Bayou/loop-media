-- name: Follow :execrows
INSERT INTO social.follows (follower_id, followee_id)
VALUES (sqlc.arg(follower_id), sqlc.arg(followee_id))
ON CONFLICT DO NOTHING;

-- name: Unfollow :exec
DELETE FROM social.follows WHERE follower_id = sqlc.arg(follower_id) AND followee_id = sqlc.arg(followee_id);

-- name: Like :execrows
INSERT INTO social.likes (user_id, video_id, creator_id)
VALUES (sqlc.arg(user_id), sqlc.arg(video_id), sqlc.arg(creator_id))
ON CONFLICT DO NOTHING;

-- name: Unlike :exec
DELETE FROM social.likes WHERE user_id = sqlc.arg(user_id) AND video_id = sqlc.arg(video_id);

-- name: Save :exec
INSERT INTO social.saves (user_id, video_id)
VALUES (sqlc.arg(user_id), sqlc.arg(video_id))
ON CONFLICT DO NOTHING;

-- name: Unsave :exec
DELETE FROM social.saves WHERE user_id = sqlc.arg(user_id) AND video_id = sqlc.arg(video_id);

-- name: Block :exec
INSERT INTO social.blocks (blocker_id, blocked_id)
VALUES (sqlc.arg(blocker_id), sqlc.arg(blocked_id))
ON CONFLICT DO NOTHING;

-- name: Unblock :exec
DELETE FROM social.blocks WHERE blocker_id = sqlc.arg(blocker_id) AND blocked_id = sqlc.arg(blocked_id);

-- name: IsBlockedEitherWay :one
SELECT EXISTS (
    SELECT 1 FROM social.blocks
    WHERE (blocker_id = sqlc.arg(a) AND blocked_id = sqlc.arg(b))
       OR (blocker_id = sqlc.arg(b) AND blocked_id = sqlc.arg(a))
);

-- name: ProfileStats :one
SELECT
    (SELECT count(*) FROM social.follows f1 WHERE f1.followee_id = sqlc.arg(user_id))::bigint AS followers,
    (SELECT count(*) FROM social.follows f2 WHERE f2.follower_id = sqlc.arg(user_id))::bigint AS following,
    (SELECT count(*) FROM social.likes l WHERE l.creator_id = sqlc.arg(user_id))::bigint AS likes,
    EXISTS (SELECT 1 FROM social.follows f3 WHERE f3.follower_id = sqlc.arg(viewer_id) AND f3.followee_id = sqlc.arg(user_id)) AS viewer_follows,
    EXISTS (SELECT 1 FROM social.blocks b WHERE b.blocker_id = sqlc.arg(viewer_id) AND b.blocked_id = sqlc.arg(user_id)) AS viewer_blocks;

-- name: VideoStats :one
SELECT
    (SELECT count(*) FROM social.likes l WHERE l.video_id = sqlc.arg(video_id))::bigint AS likes,
    (SELECT count(*) FROM social.comments c WHERE c.video_id = sqlc.arg(video_id))::bigint AS comments,
    (SELECT count(*) FROM social.saves s WHERE s.video_id = sqlc.arg(video_id))::bigint AS saves,
    EXISTS (SELECT 1 FROM social.likes l2 WHERE l2.video_id = sqlc.arg(video_id) AND l2.user_id = sqlc.arg(viewer_id)) AS liked,
    EXISTS (SELECT 1 FROM social.saves s2 WHERE s2.video_id = sqlc.arg(video_id) AND s2.user_id = sqlc.arg(viewer_id)) AS saved;

-- name: IsFollowing :one
SELECT EXISTS (SELECT 1 FROM social.follows WHERE follower_id = sqlc.arg(follower_id) AND followee_id = sqlc.arg(followee_id));
