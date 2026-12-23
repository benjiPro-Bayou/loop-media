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
    EXISTS (SELECT 1 FROM social.follow_requests r WHERE r.follower_id = sqlc.arg(viewer_id) AND r.followee_id = sqlc.arg(user_id)) AS viewer_requested,
    EXISTS (SELECT 1 FROM social.follows f4 WHERE f4.follower_id = sqlc.arg(viewer_id) AND f4.followee_id = sqlc.arg(user_id) AND f4.notify_posts) AS viewer_notified,
    EXISTS (SELECT 1 FROM social.blocks b WHERE b.blocker_id = sqlc.arg(viewer_id) AND b.blocked_id = sqlc.arg(user_id)) AS viewer_blocks;

-- name: VideoStats :one
SELECT
    (SELECT count(*) FROM social.likes l WHERE l.video_id = sqlc.arg(video_id))::bigint AS likes,
    (SELECT count(*) FROM social.comments c WHERE c.video_id = sqlc.arg(video_id) AND c.deleted_at IS NULL)::bigint AS comments,
    (SELECT count(*) FROM social.saves s WHERE s.video_id = sqlc.arg(video_id))::bigint AS saves,
    EXISTS (SELECT 1 FROM social.likes l2 WHERE l2.video_id = sqlc.arg(video_id) AND l2.user_id = sqlc.arg(viewer_id)) AS liked,
    EXISTS (SELECT 1 FROM social.saves s2 WHERE s2.video_id = sqlc.arg(video_id) AND s2.user_id = sqlc.arg(viewer_id)) AS saved,
    (SELECT count(*) FROM social.reposts r WHERE r.video_id = sqlc.arg(video_id))::bigint AS reposts,
    EXISTS (SELECT 1 FROM social.reposts r2 WHERE r2.video_id = sqlc.arg(video_id) AND r2.user_id = sqlc.arg(viewer_id)) AS reposted;

-- name: IsFollowing :one
SELECT EXISTS (SELECT 1 FROM social.follows WHERE follower_id = sqlc.arg(follower_id) AND followee_id = sqlc.arg(followee_id));

-- name: EngagementAsOf :many
-- Likes, comments and saves made up to as_of, for the For You feed
-- (ADR 0056). Counting only up to a fixed time keeps the ranking the same
-- on every page of one scroll.
SELECT ids.video_id::uuid AS video_id,
    (SELECT count(*) FROM social.likes l WHERE l.video_id = ids.video_id AND l.created_at <= sqlc.arg(as_of)::timestamptz)::bigint AS likes,
    (SELECT count(*) FROM social.comments c WHERE c.video_id = ids.video_id AND c.created_at <= sqlc.arg(as_of)::timestamptz
        AND (c.deleted_at IS NULL OR c.deleted_at > sqlc.arg(as_of)::timestamptz))::bigint AS comments,
    (SELECT count(*) FROM social.saves s WHERE s.video_id = ids.video_id AND s.created_at <= sqlc.arg(as_of)::timestamptz)::bigint AS saves
FROM unnest(sqlc.arg(video_ids)::uuid[]) AS ids(video_id);

-- name: FollowingAsOf :many
SELECT followee_id FROM social.follows
WHERE follower_id = sqlc.arg(follower_id) AND created_at <= sqlc.arg(as_of)::timestamptz;

-- name: BlockedEitherWayIDs :many
SELECT (CASE WHEN b.blocker_id = sqlc.arg(user_id) THEN b.blocked_id ELSE b.blocker_id END)::uuid AS user_id
FROM social.blocks b
WHERE b.blocker_id = sqlc.arg(user_id) OR b.blocked_id = sqlc.arg(user_id);

-- name: ListLikes :many
-- Videos a user liked, latest first.
SELECT video_id AS id, created_at FROM social.likes
WHERE user_id = sqlc.arg(user_id)
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (created_at, video_id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at DESC, video_id DESC
LIMIT sqlc.arg(row_limit);

-- name: ListSaves :many
-- Videos a user saved, latest first.
SELECT video_id AS id, created_at FROM social.saves
WHERE user_id = sqlc.arg(user_id)
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (created_at, video_id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at DESC, video_id DESC
LIMIT sqlc.arg(row_limit);

-- name: ListBlocks :many
-- People a user blocked, latest first.
SELECT blocked_id AS id, created_at FROM social.blocks
WHERE blocker_id = sqlc.arg(user_id)
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (created_at, blocked_id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at DESC, blocked_id DESC
LIMIT sqlc.arg(row_limit);

-- name: ListFollowers :many
-- Who follows a user, latest first.
SELECT follower_id AS id, created_at FROM social.follows
WHERE followee_id = sqlc.arg(user_id)
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (created_at, follower_id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at DESC, follower_id DESC
LIMIT sqlc.arg(row_limit);

-- name: ListFollowing :many
-- Whom a user follows, latest first.
SELECT followee_id AS id, created_at FROM social.follows
WHERE follower_id = sqlc.arg(user_id)
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (created_at, followee_id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at DESC, followee_id DESC
LIMIT sqlc.arg(row_limit);

-- name: RequestFollow :execrows
INSERT INTO social.follow_requests (follower_id, followee_id)
VALUES (sqlc.arg(follower_id), sqlc.arg(followee_id))
ON CONFLICT DO NOTHING;

-- name: DeleteFollowRequest :execrows
DELETE FROM social.follow_requests WHERE follower_id = sqlc.arg(follower_id) AND followee_id = sqlc.arg(followee_id);

-- name: TakeFollowRequests :many
-- Removes up to row_limit requests to follow a user and returns who asked.
DELETE FROM social.follow_requests r
WHERE r.followee_id = sqlc.arg(followee_id)
  AND r.follower_id IN (SELECT o.follower_id FROM social.follow_requests o
                        WHERE o.followee_id = sqlc.arg(followee_id)
                        ORDER BY o.created_at LIMIT sqlc.arg(row_limit))
RETURNING r.follower_id;

-- name: ListFollowRequests :many
-- Who asked to follow a user, latest first.
SELECT follower_id AS id, created_at FROM social.follow_requests
WHERE followee_id = sqlc.arg(user_id)
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (created_at, follower_id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at DESC, follower_id DESC
LIMIT sqlc.arg(row_limit);

-- name: FollowedAmong :many
-- Those of the users that follower follows.
SELECT followee_id FROM social.follows
WHERE follower_id = sqlc.arg(follower_id) AND followee_id = ANY(sqlc.arg(user_ids)::uuid[]);

-- name: ListFollowedIDs :many
-- Everyone a user follows, and whether they follow back.
SELECT f.followee_id, EXISTS (SELECT 1 FROM social.follows b WHERE b.follower_id = f.followee_id AND b.followee_id = f.follower_id) AS mutual
FROM social.follows f WHERE f.follower_id = sqlc.arg(follower_id);
