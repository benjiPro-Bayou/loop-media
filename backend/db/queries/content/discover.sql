-- name: InsertSound :exec
-- One original sound per source video; a redelivered result changes nothing.
INSERT INTO content.sounds (id, owner_id, source_video_id, title, duration_ms, audio_key)
VALUES (sqlc.arg(id), sqlc.arg(owner_id), sqlc.arg(source_video_id), sqlc.arg(title), sqlc.arg(duration_ms), sqlc.arg(audio_key))
ON CONFLICT (source_video_id) DO NOTHING;

-- name: SetOwnSound :exec
-- A video that used no picked sound uses its own original sound.
UPDATE content.videos v SET sound_id = s.id
FROM content.sounds s
WHERE v.id = sqlc.arg(video_id) AND s.source_video_id = v.id AND v.sound_id IS NULL;

-- name: GetListedSound :one
-- A sound whose source video is published, with how many published videos use it.
SELECT s.*, (SELECT count(*) FROM content.videos u WHERE u.sound_id = s.id AND u.state = 'published' AND u.audience = 'everyone')::bigint AS video_count
FROM content.sounds s JOIN content.videos v ON v.id = s.source_video_id
WHERE s.id = sqlc.arg(id) AND v.state = 'published' AND v.audience = 'everyone';

-- name: SearchSounds :many
-- Listed sounds whose title contains q (case-insensitive), newest first.
SELECT s.*, (SELECT count(*) FROM content.videos u WHERE u.sound_id = s.id AND u.state = 'published' AND u.audience = 'everyone')::bigint AS video_count
FROM content.sounds s
JOIN content.videos v ON v.id = s.source_video_id AND v.state = 'published' AND v.audience = 'everyone'
WHERE s.title ILIKE '%' || sqlc.arg(q)::text || '%'
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (s.created_at, s.id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY s.created_at DESC, s.id DESC
LIMIT sqlc.arg(row_limit);

-- name: TrendingSounds :many
-- Listed sounds ranked by published videos using them since sqlc.arg(since).
SELECT s.*, count(u.id)::bigint AS video_count
FROM content.sounds s
JOIN content.videos v ON v.id = s.source_video_id AND v.state = 'published' AND v.audience = 'everyone'
JOIN content.videos u ON u.sound_id = s.id AND u.state = 'published' AND u.audience = 'everyone' AND u.published_at >= sqlc.arg(since)::timestamptz
GROUP BY s.id
ORDER BY count(u.id) DESC, max(u.published_at) DESC, s.id DESC
LIMIT sqlc.arg(row_limit);

-- name: ListBySound :many
SELECT * FROM content.videos
WHERE sound_id = sqlc.arg(sound_id) AND state = 'published' AND audience = 'everyone'
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (published_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY published_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: InsertPlaylist :one
INSERT INTO content.playlists (id, owner_id, name) VALUES (sqlc.arg(id), sqlc.arg(owner_id), sqlc.arg(name))
RETURNING *;

-- name: CountPlaylists :one
SELECT count(*) FROM content.playlists WHERE owner_id = sqlc.arg(owner_id);

-- name: GetPlaylist :one
SELECT p.*, (SELECT count(*) FROM content.playlist_videos pv JOIN content.videos v ON v.id = pv.video_id
             WHERE pv.playlist_id = p.id AND v.state = 'published' AND v.audience = 'everyone')::bigint AS video_count
FROM content.playlists p WHERE p.id = sqlc.arg(id);

-- name: RenamePlaylist :one
UPDATE content.playlists SET name = sqlc.arg(name) WHERE id = sqlc.arg(id) AND owner_id = sqlc.arg(owner_id)
RETURNING *;

-- name: DeletePlaylist :execrows
DELETE FROM content.playlists WHERE id = sqlc.arg(id) AND owner_id = sqlc.arg(owner_id);

-- name: ListPlaylists :many
-- A user's playlists, newest first, with their published video counts.
SELECT p.*, (SELECT count(*) FROM content.playlist_videos pv JOIN content.videos v ON v.id = pv.video_id
             WHERE pv.playlist_id = p.id AND v.state = 'published' AND v.audience = 'everyone')::bigint AS video_count
FROM content.playlists p
WHERE p.owner_id = sqlc.arg(owner_id)
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (p.created_at, p.id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY p.created_at DESC, p.id DESC
LIMIT sqlc.arg(row_limit);

-- name: CountPlaylistVideos :one
SELECT count(*) FROM content.playlist_videos WHERE playlist_id = sqlc.arg(playlist_id);

-- name: AddPlaylistVideo :exec
INSERT INTO content.playlist_videos (playlist_id, video_id) VALUES (sqlc.arg(playlist_id), sqlc.arg(video_id))
ON CONFLICT DO NOTHING;

-- name: RemovePlaylistVideo :exec
DELETE FROM content.playlist_videos WHERE playlist_id = sqlc.arg(playlist_id) AND video_id = sqlc.arg(video_id);

-- name: ListPlaylistVideos :many
-- Published videos in a playlist, most recently added first; the cursor
-- walks (added_at, video id).
SELECT v.*, pv.added_at
FROM content.playlist_videos pv JOIN content.videos v ON v.id = pv.video_id
WHERE pv.playlist_id = sqlc.arg(playlist_id) AND v.state = 'published' AND v.audience = 'everyone'
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (pv.added_at, v.id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY pv.added_at DESC, v.id DESC
LIMIT sqlc.arg(row_limit);

-- name: GetSoundByID :one
SELECT * FROM content.sounds WHERE id = sqlc.arg(id);
