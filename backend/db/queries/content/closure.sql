-- name: EraseVideos :many
-- A closed account's videos (ADR 0066); the media worker deletes the files
-- of those returned.
UPDATE content.videos SET state = 'removed', deleted_at = coalesce(deleted_at, now()), purged_at = now(), caption = '', location = ''
WHERE creator_id = sqlc.arg(creator_id) AND purged_at IS NULL
RETURNING id;

-- name: ErasePlaylists :exec
DELETE FROM content.playlists WHERE owner_id = sqlc.arg(owner_id);

-- name: EraseSoundTitles :exec
-- The title names the owner.
UPDATE content.sounds SET title = 'Original sound' WHERE owner_id = sqlc.arg(owner_id);

-- name: ExportContent :one
SELECT jsonb_build_object(
    'videos', (SELECT coalesce(jsonb_agg(jsonb_build_object('id', v.id, 'caption', v.caption, 'state', v.state, 'audience', v.audience, 'location', v.location,
                   'duration_ms', v.duration_ms, 'created_at', v.created_at, 'published_at', v.published_at, 'deleted_at', v.deleted_at) ORDER BY v.created_at), '[]')
               FROM content.videos v WHERE v.creator_id = sqlc.arg(user_id)),
    'playlists', (SELECT coalesce(jsonb_agg(jsonb_build_object('id', p.id, 'name', p.name, 'created_at', p.created_at,
                   'video_ids', (SELECT coalesce(jsonb_agg(pv.video_id ORDER BY pv.added_at), '[]') FROM content.playlist_videos pv WHERE pv.playlist_id = p.id)) ORDER BY p.created_at), '[]')
               FROM content.playlists p WHERE p.owner_id = sqlc.arg(user_id))
)::jsonb AS data;
