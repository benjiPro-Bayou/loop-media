-- Erasing a closed account (ADR 0066) and exporting one.

-- name: EraseCommentLikeCounts :exec
UPDATE social.comments c SET likes_count = c.likes_count - 1
FROM social.comment_likes l WHERE l.comment_id = c.id AND l.user_id = sqlc.arg(user_id);

-- name: EraseCommentLikes :exec
DELETE FROM social.comment_likes WHERE user_id = sqlc.arg(user_id);

-- name: EraseComments :exec
-- Replies, likes, versions and pins go with them.
DELETE FROM social.comments WHERE author_id = sqlc.arg(user_id);

-- name: EraseFollows :exec
DELETE FROM social.follows WHERE follower_id = sqlc.arg(user_id) OR followee_id = sqlc.arg(user_id);

-- name: EraseFollowRequests :exec
DELETE FROM social.follow_requests WHERE follower_id = sqlc.arg(user_id) OR followee_id = sqlc.arg(user_id);

-- name: EraseBlocks :exec
DELETE FROM social.blocks WHERE blocker_id = sqlc.arg(user_id) OR blocked_id = sqlc.arg(user_id);

-- name: EraseLikes :exec
DELETE FROM social.likes WHERE user_id = sqlc.arg(user_id) OR creator_id = sqlc.arg(user_id);

-- name: EraseSaves :exec
DELETE FROM social.saves WHERE user_id = sqlc.arg(user_id);

-- name: ExportSocial :one
SELECT jsonb_build_object(
    'comments', (SELECT coalesce(jsonb_agg(jsonb_build_object('id', c.id, 'video_id', c.video_id, 'reply_to', c.parent_id, 'body', c.body, 'created_at', c.created_at, 'edited_at', c.edited_at) ORDER BY c.created_at), '[]')
                 FROM social.comments c WHERE c.author_id = sqlc.arg(user_id) AND c.deleted_at IS NULL),
    'liked_videos', (SELECT coalesce(jsonb_agg(jsonb_build_object('video_id', l.video_id, 'at', l.created_at) ORDER BY l.created_at), '[]') FROM social.likes l WHERE l.user_id = sqlc.arg(user_id)),
    'liked_comments', (SELECT coalesce(jsonb_agg(jsonb_build_object('comment_id', cl.comment_id, 'at', cl.created_at) ORDER BY cl.created_at), '[]') FROM social.comment_likes cl WHERE cl.user_id = sqlc.arg(user_id)),
    'saved_videos', (SELECT coalesce(jsonb_agg(jsonb_build_object('video_id', s.video_id, 'at', s.created_at) ORDER BY s.created_at), '[]') FROM social.saves s WHERE s.user_id = sqlc.arg(user_id)),
    'reposts', (SELECT coalesce(jsonb_agg(jsonb_build_object('video_id', rp.video_id, 'at', rp.created_at) ORDER BY rp.created_at), '[]') FROM social.reposts rp WHERE rp.user_id = sqlc.arg(user_id)),
    'following', (SELECT coalesce(jsonb_agg(jsonb_build_object('user_id', f.followee_id, 'since', f.created_at) ORDER BY f.created_at), '[]') FROM social.follows f WHERE f.follower_id = sqlc.arg(user_id)),
    'followers', (SELECT coalesce(jsonb_agg(jsonb_build_object('user_id', g.follower_id, 'since', g.created_at) ORDER BY g.created_at), '[]') FROM social.follows g WHERE g.followee_id = sqlc.arg(user_id)),
    'follow_requests_sent', (SELECT coalesce(jsonb_agg(jsonb_build_object('user_id', r.followee_id, 'at', r.created_at) ORDER BY r.created_at), '[]') FROM social.follow_requests r WHERE r.follower_id = sqlc.arg(user_id)),
    'blocked', (SELECT coalesce(jsonb_agg(jsonb_build_object('user_id', b.blocked_id, 'since', b.created_at) ORDER BY b.created_at), '[]') FROM social.blocks b WHERE b.blocker_id = sqlc.arg(user_id))
)::jsonb AS data;
