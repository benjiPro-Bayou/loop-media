-- name: InsertSafetyCase :execrows
INSERT INTO moderation.safety_cases (id, video_id, creator_id, source, kind, distance, frame_ms)
VALUES (sqlc.arg(id), sqlc.arg(video_id), sqlc.arg(creator_id), sqlc.arg(source), sqlc.arg(kind), sqlc.arg(distance), sqlc.arg(frame_ms))
ON CONFLICT (video_id) DO NOTHING;

-- name: ListSafetyCases :many
SELECT * FROM moderation.safety_cases
WHERE status = sqlc.arg(status)
  AND (sqlc.narg(after_at)::timestamptz IS NULL OR (created_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: DecideSafetyCase :one
UPDATE moderation.safety_cases
SET status = sqlc.arg(status), hotline = sqlc.arg(hotline), reference = sqlc.arg(reference), note = sqlc.arg(note),
    decided_by = sqlc.arg(decided_by), decided_at = now()
WHERE id = sqlc.arg(id) AND status = 'open'
RETURNING *;

-- name: GetSafetyCase :one
SELECT * FROM moderation.safety_cases WHERE id = sqlc.arg(id);

-- name: CountOpenSafetyCases :one
SELECT count(*) FROM moderation.safety_cases WHERE status = 'open';
