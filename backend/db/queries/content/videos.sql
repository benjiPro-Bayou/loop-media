-- name: InsertVideo :one
INSERT INTO content.videos (id, creator_id, state, caption, content_type, size_bytes, object_key, look, sound_id,
                            audience, allow_comments, allow_duet, location, cover_ms, publish_at, edit, remix_of, remix)
VALUES (sqlc.arg(id), sqlc.arg(creator_id), 'awaiting_upload', sqlc.arg(caption), sqlc.arg(content_type), sqlc.arg(size_bytes), sqlc.arg(object_key), sqlc.narg(look), sqlc.narg(sound_id),
        sqlc.arg(audience), sqlc.arg(allow_comments), sqlc.arg(allow_duet), sqlc.arg(location), sqlc.narg(cover_ms), sqlc.narg(publish_at), sqlc.narg(edit), sqlc.narg(remix_of), sqlc.narg(remix))
RETURNING *;

-- name: GetVideo :one
SELECT * FROM content.videos WHERE id = sqlc.arg(id);

-- name: GetVideoForUpdate :one
SELECT * FROM content.videos WHERE id = sqlc.arg(id) FOR UPDATE;

-- name: MarkUploaded :one
UPDATE content.videos SET state = 'uploaded', uploaded_at = now()
WHERE id = sqlc.arg(id) AND state = 'awaiting_upload'
RETURNING *;

-- name: ListPublished :many
SELECT * FROM content.videos
WHERE state = 'published' AND audience = 'everyone'
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (published_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY published_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: ListFrom :many
-- Newest videos of some creators (the Following feed, ADR 0065): those for
-- everyone, and those for friends of creators who are friends.
SELECT * FROM content.videos
WHERE state = 'published' AND creator_id = ANY(sqlc.arg(creators)::uuid[])
  AND (audience = 'everyone' OR (audience = 'friends' AND creator_id = ANY(sqlc.arg(friends)::uuid[])))
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (published_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY published_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: PublishVideo :one
-- Used by the moderation gate (later sprint) and by tests.
UPDATE content.videos SET state = 'published', published_at = sqlc.arg(published_at)
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: RemoveVideo :one
UPDATE content.videos SET state = 'removed'
WHERE id = sqlc.arg(id) AND state <> 'removed'
RETURNING *;

-- name: ListByCreator :many
-- Published videos the viewer may watch (friend: they follow each
-- other), plus all the creator's own videos when include_own is set.
-- Removed videos never appear.
SELECT * FROM content.videos
WHERE creator_id = sqlc.arg(creator_id)
  AND ((state = 'published' AND (audience = 'everyone' OR (audience = 'friends' AND sqlc.arg(friend)::boolean)))
       OR (sqlc.arg(include_own)::boolean AND state <> 'removed'))
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (created_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: ListPublishedAfter :many
-- Keyset walk over published videos, for "core-api search-reindex".
SELECT * FROM content.videos WHERE state = 'published' AND audience = 'everyone' AND id > sqlc.arg(after) ORDER BY id LIMIT sqlc.arg(lim);

-- name: MarkTranscoded :one
-- The media pipeline finished. Only an uploaded video moves on, so a
-- redelivered result (or one for a removed video) changes nothing.
-- new_state is published, or in_review for the new-account hold.
UPDATE content.videos
SET state = sqlc.arg(new_state), published_at = sqlc.arg(published_at), media_prefix = sqlc.arg(media_prefix),
    duration_ms = sqlc.arg(duration_ms), width = sqlc.arg(width), height = sqlc.arg(height)
WHERE id = sqlc.arg(id) AND state = 'uploaded'
RETURNING *;

-- name: MarkRejected :one
UPDATE content.videos SET state = 'rejected', reject_reason = sqlc.arg(reason)
WHERE id = sqlc.arg(id) AND state = 'uploaded'
RETURNING *;

-- name: AdminListVideos :many
-- Staff content list, newest first: any state, or one state; q matches the
-- ID exactly or the caption as a substring (case-insensitive).
SELECT * FROM content.videos
WHERE (sqlc.narg(state)::content.video_state IS NULL OR state = sqlc.narg(state)::content.video_state)
  AND (sqlc.arg(q)::text = '' OR id::text = sqlc.arg(q)::text OR caption ILIKE '%' || sqlc.arg(q)::text || '%')
  AND (sqlc.narg(creator_id)::uuid IS NULL OR creator_id = sqlc.narg(creator_id)::uuid)
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (created_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: RestoreVideo :one
-- Puts a removed video back; only one that was transcoded can play.
UPDATE content.videos SET state = 'published', published_at = coalesce(published_at, now())
WHERE id = sqlc.arg(id) AND state = 'removed' AND deleted_at IS NULL AND media_prefix IS NOT NULL
RETURNING *;

-- name: CountByCreator :one
SELECT count(*) AS total, count(*) FILTER (WHERE state = 'published') AS published
FROM content.videos WHERE creator_id = sqlc.arg(creator_id);

-- name: CountTranscodedByCreator :one
-- Videos of a creator that passed the media pipeline, other than this one.
SELECT count(*) FROM content.videos
WHERE creator_id = sqlc.arg(creator_id) AND media_prefix IS NOT NULL AND id <> sqlc.arg(id);

-- name: ReleaseVideo :one
-- A moderator cleared a held video (new-account hold). A video with a
-- publish time still ahead waits for it.
UPDATE content.videos
SET state = CASE WHEN publish_at > now() THEN 'scheduled'::content.video_state ELSE 'published'::content.video_state END,
    published_at = CASE WHEN publish_at > now() THEN NULL ELSE now() END
WHERE id = sqlc.arg(id) AND state = 'in_review'
RETURNING *;

-- name: UpdatePostOptions :one
UPDATE content.videos
SET audience = coalesce(sqlc.narg(audience), audience),
    allow_comments = coalesce(sqlc.narg(allow_comments), allow_comments),
    allow_duet = coalesce(sqlc.narg(allow_duet), allow_duet),
    location = coalesce(sqlc.narg(location), location),
    caption = coalesce(sqlc.narg(caption), caption)
WHERE id = sqlc.arg(id) AND state <> 'removed'
RETURNING *;

-- name: ScheduleVideo :one
-- After the media pipeline: publish later instead of now.
UPDATE content.videos SET state = 'scheduled'
WHERE id = sqlc.arg(id) AND state IN ('uploaded', 'in_review') AND publish_at > now()
RETURNING *;

-- name: PublishDue :many
-- Scheduled videos whose time has come.
UPDATE content.videos SET state = 'published', published_at = publish_at
WHERE state = 'scheduled' AND publish_at <= sqlc.arg(now)
RETURNING *;

-- name: RankPool :many
-- Candidates for the For You feed (ADR 0056): published for everyone in
-- (since, as_of], newest first.
SELECT * FROM content.videos
WHERE state = 'published' AND audience = 'everyone'
  AND published_at > sqlc.arg(since_at)::timestamptz
  AND published_at <= sqlc.arg(as_of)::timestamptz
ORDER BY published_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: HoldPublished :one
-- Automated moderation (ADR 0057) takes a published video out of view
-- until a moderator releases it (ReleaseVideo) or removes it.
UPDATE content.videos SET state = 'in_review', published_at = NULL
WHERE id = sqlc.arg(id) AND state = 'published'
RETURNING *;

-- name: DeleteOwnVideo :one
-- The creator deletes their video (ADR 0062). One a moderator removed stays
-- as it is, for the appeal.
UPDATE content.videos SET state = 'removed', deleted_at = now()
WHERE id = sqlc.arg(id) AND creator_id = sqlc.arg(creator_id) AND state <> 'removed'
RETURNING *;

-- name: PurgeDeletedVideos :many
-- Deleted videos whose original file may go now.
UPDATE content.videos SET purged_at = now(), caption = '', location = ''
WHERE deleted_at < sqlc.arg(before)::timestamptz AND purged_at IS NULL
RETURNING id;

-- name: PublishedByIDs :many
SELECT * FROM content.videos WHERE id = ANY(sqlc.arg(ids)::uuid[]) AND state = 'published';
