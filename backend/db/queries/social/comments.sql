-- name: InsertComment :one
INSERT INTO social.comments (id, video_id, author_id, parent_id, body)
VALUES (sqlc.arg(id), sqlc.arg(video_id), sqlc.arg(author_id), sqlc.arg(parent_id), sqlc.arg(body))
RETURNING *;

-- The four reads below return the same columns: the comment, its counts
-- and the viewer's own like. Comments by people blocked either way are
-- left out of lists.

-- name: ListComments :many
SELECT c.id, c.video_id, c.author_id, c.parent_id, c.body, c.created_at, c.edited_at, c.likes_count,
    (SELECT count(*) FROM social.comments r WHERE r.parent_id = c.id AND r.deleted_at IS NULL
        AND NOT EXISTS (SELECT 1 FROM social.blocks b WHERE (b.blocker_id = sqlc.arg(viewer_id) AND b.blocked_id = r.author_id)
                                                         OR (b.blocker_id = r.author_id AND b.blocked_id = sqlc.arg(viewer_id))))::bigint AS replies_count,
    EXISTS (SELECT 1 FROM social.comment_likes l WHERE l.comment_id = c.id AND l.user_id = sqlc.arg(viewer_id)) AS liked,
    EXISTS (SELECT 1 FROM social.comment_pins p WHERE p.comment_id = c.id) AS pinned
FROM social.comments c
WHERE c.video_id = sqlc.arg(video_id) AND c.parent_id IS NULL AND c.deleted_at IS NULL
  AND NOT EXISTS (SELECT 1 FROM social.blocks b2 WHERE (b2.blocker_id = sqlc.arg(viewer_id) AND b2.blocked_id = c.author_id)
                                                    OR (b2.blocker_id = c.author_id AND b2.blocked_id = sqlc.arg(viewer_id)))
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (c.created_at, c.id) > (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY c.created_at, c.id
LIMIT sqlc.arg(row_limit);

-- name: ListTopComments :many
-- Most liked first, then newest. The pinned comment is left out: it leads
-- the first page (PinnedComment).
SELECT c.id, c.video_id, c.author_id, c.parent_id, c.body, c.created_at, c.edited_at, c.likes_count,
    (SELECT count(*) FROM social.comments r WHERE r.parent_id = c.id AND r.deleted_at IS NULL
        AND NOT EXISTS (SELECT 1 FROM social.blocks b WHERE (b.blocker_id = sqlc.arg(viewer_id) AND b.blocked_id = r.author_id)
                                                         OR (b.blocker_id = r.author_id AND b.blocked_id = sqlc.arg(viewer_id))))::bigint AS replies_count,
    EXISTS (SELECT 1 FROM social.comment_likes l WHERE l.comment_id = c.id AND l.user_id = sqlc.arg(viewer_id)) AS liked,
    EXISTS (SELECT 1 FROM social.comment_pins p WHERE p.comment_id = c.id) AS pinned
FROM social.comments c
WHERE c.video_id = sqlc.arg(video_id) AND c.parent_id IS NULL AND c.deleted_at IS NULL
  AND NOT EXISTS (SELECT 1 FROM social.comment_pins p2 WHERE p2.comment_id = c.id)
  AND NOT EXISTS (SELECT 1 FROM social.blocks b2 WHERE (b2.blocker_id = sqlc.arg(viewer_id) AND b2.blocked_id = c.author_id)
                                                    OR (b2.blocker_id = c.author_id AND b2.blocked_id = sqlc.arg(viewer_id)))
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (c.likes_count, c.created_at, c.id) < (sqlc.arg(after_likes)::bigint, sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY c.likes_count DESC, c.created_at DESC, c.id DESC
LIMIT sqlc.arg(row_limit);

-- name: ListReplies :many
SELECT c.id, c.video_id, c.author_id, c.parent_id, c.body, c.created_at, c.edited_at, c.likes_count,
    (SELECT count(*) FROM social.comments r WHERE r.parent_id = c.id AND r.deleted_at IS NULL
        AND NOT EXISTS (SELECT 1 FROM social.blocks b WHERE (b.blocker_id = sqlc.arg(viewer_id) AND b.blocked_id = r.author_id)
                                                         OR (b.blocker_id = r.author_id AND b.blocked_id = sqlc.arg(viewer_id))))::bigint AS replies_count,
    EXISTS (SELECT 1 FROM social.comment_likes l WHERE l.comment_id = c.id AND l.user_id = sqlc.arg(viewer_id)) AS liked,
    EXISTS (SELECT 1 FROM social.comment_pins p WHERE p.comment_id = c.id) AS pinned
FROM social.comments c
WHERE c.parent_id = sqlc.arg(parent_id)::uuid AND c.deleted_at IS NULL
  AND NOT EXISTS (SELECT 1 FROM social.blocks b2 WHERE (b2.blocker_id = sqlc.arg(viewer_id) AND b2.blocked_id = c.author_id)
                                                    OR (b2.blocker_id = c.author_id AND b2.blocked_id = sqlc.arg(viewer_id)))
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (c.created_at, c.id) > (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY c.created_at, c.id
LIMIT sqlc.arg(row_limit);

-- name: GetCommentView :one
SELECT c.id, c.video_id, c.author_id, c.parent_id, c.body, c.created_at, c.edited_at, c.likes_count,
    (SELECT count(*) FROM social.comments r WHERE r.parent_id = c.id AND r.deleted_at IS NULL
        AND NOT EXISTS (SELECT 1 FROM social.blocks b WHERE (b.blocker_id = sqlc.arg(viewer_id) AND b.blocked_id = r.author_id)
                                                         OR (b.blocker_id = r.author_id AND b.blocked_id = sqlc.arg(viewer_id))))::bigint AS replies_count,
    EXISTS (SELECT 1 FROM social.comment_likes l WHERE l.comment_id = c.id AND l.user_id = sqlc.arg(viewer_id)) AS liked,
    EXISTS (SELECT 1 FROM social.comment_pins p WHERE p.comment_id = c.id) AS pinned
FROM social.comments c
WHERE c.id = sqlc.arg(id) AND c.deleted_at IS NULL;

-- name: PinnedCommentID :one
SELECT comment_id FROM social.comment_pins WHERE video_id = sqlc.arg(video_id);

-- name: GetComment :one
SELECT * FROM social.comments WHERE id = sqlc.arg(id) AND deleted_at IS NULL;

-- name: GetCommentAny :one
-- Deleted comments too, for moderators.
SELECT * FROM social.comments WHERE id = sqlc.arg(id);

-- name: LockComment :one
SELECT * FROM social.comments WHERE id = sqlc.arg(id) AND deleted_at IS NULL FOR UPDATE;

-- name: InsertCommentVersion :exec
INSERT INTO social.comment_versions (comment_id, body) VALUES (sqlc.arg(comment_id), sqlc.arg(body));

-- name: ListCommentVersions :many
SELECT * FROM social.comment_versions WHERE comment_id = sqlc.arg(comment_id) ORDER BY replaced_at DESC LIMIT 50;

-- name: UpdateCommentBody :exec
UPDATE social.comments SET body = sqlc.arg(body), edited_at = now() WHERE id = sqlc.arg(id);

-- name: DeleteComment :exec
-- Hides a comment and its replies; PurgeDeletedComments removes the rows.
UPDATE social.comments SET deleted_at = now(), deleted_by = sqlc.arg(deleted_by)
WHERE (id = sqlc.arg(id) OR parent_id = sqlc.arg(id)) AND deleted_at IS NULL;

-- name: PurgeDeletedComments :execrows
DELETE FROM social.comments WHERE deleted_at < sqlc.arg(before)::timestamptz;

-- name: PurgeCommentVersions :execrows
DELETE FROM social.comment_versions WHERE replaced_at < sqlc.arg(before)::timestamptz;

-- name: InsertCommentLike :execrows
INSERT INTO social.comment_likes (comment_id, user_id) VALUES (sqlc.arg(comment_id), sqlc.arg(user_id))
ON CONFLICT DO NOTHING;

-- name: DeleteCommentLike :execrows
DELETE FROM social.comment_likes WHERE comment_id = sqlc.arg(comment_id) AND user_id = sqlc.arg(user_id);

-- name: AddCommentLikes :exec
UPDATE social.comments SET likes_count = likes_count + sqlc.arg(delta)::bigint WHERE id = sqlc.arg(id);

-- name: PinComment :exec
INSERT INTO social.comment_pins (video_id, comment_id) VALUES (sqlc.arg(video_id), sqlc.arg(comment_id))
ON CONFLICT (video_id) DO UPDATE SET comment_id = excluded.comment_id, pinned_at = now();

-- name: UnpinComment :exec
DELETE FROM social.comment_pins WHERE comment_id = sqlc.arg(comment_id);

-- name: RecentCommentCounts :one
-- Spam check (ADR 0057): an author's comments in the window, and how many
-- of them have this exact body. Deleted ones count, so deleting does not
-- reset the limit.
SELECT count(*)::bigint AS total,
       count(*) FILTER (WHERE body = sqlc.arg(body))::bigint AS same
FROM social.comments
WHERE author_id = sqlc.arg(author_id) AND created_at > sqlc.arg(since_at)::timestamptz;
