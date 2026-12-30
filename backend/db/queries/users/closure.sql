-- name: PutClosure :one
-- Asking twice keeps the first date.
INSERT INTO users.closures (user_id, kind, erase_at)
VALUES (sqlc.arg(user_id), sqlc.arg(kind), sqlc.narg(erase_at))
ON CONFLICT (user_id) DO UPDATE SET kind = excluded.kind,
    requested_at = CASE WHEN users.closures.kind = excluded.kind THEN users.closures.requested_at ELSE excluded.requested_at END,
    erase_at     = CASE WHEN users.closures.kind = excluded.kind THEN users.closures.erase_at ELSE excluded.erase_at END
WHERE users.closures.erased_at IS NULL
RETURNING *;

-- name: DeleteClosure :execrows
DELETE FROM users.closures WHERE user_id = sqlc.arg(user_id) AND erased_at IS NULL;

-- name: GetClosure :one
SELECT * FROM users.closures WHERE user_id = sqlc.arg(user_id);

-- name: ClosedAmong :many
SELECT user_id FROM users.closures WHERE user_id = ANY(sqlc.arg(user_ids)::uuid[]);

-- name: DueClosures :many
SELECT user_id FROM users.closures
WHERE erase_at <= sqlc.arg(now)::timestamptz AND erased_at IS NULL
ORDER BY erase_at LIMIT sqlc.arg(row_limit);

-- name: LockDueClosure :one
-- No row when the owner came back meanwhile.
SELECT * FROM users.closures
WHERE user_id = sqlc.arg(user_id) AND erase_at <= sqlc.arg(now)::timestamptz AND erased_at IS NULL
FOR UPDATE;

-- name: PostponeErasure :exec
UPDATE users.closures SET erase_at = sqlc.arg(erase_at)::timestamptz
WHERE user_id = sqlc.arg(user_id) AND erased_at IS NULL AND kind = 'deletion';

-- name: MarkErased :exec
UPDATE users.closures SET erased_at = now() WHERE user_id = sqlc.arg(user_id);

-- name: AnonymizeUser :exec
UPDATE users.users SET handle = sqlc.arg(handle), display_name = 'Deleted account', bio = '', link = NULL, photo = NULL, handle_changed_at = NULL
WHERE id = sqlc.arg(id);

-- name: EraseSettings :exec
DELETE FROM users.settings WHERE user_id = sqlc.arg(user_id);

-- name: EraseScreenTime :exec
DELETE FROM users.screen_time WHERE user_id = sqlc.arg(user_id);

-- name: EraseFamilyInvites :exec
DELETE FROM users.family_invites WHERE parent_id = sqlc.arg(user_id);

-- name: EraseFamilyLinks :exec
DELETE FROM users.family_links WHERE parent_id = sqlc.arg(user_id) OR teen_id = sqlc.arg(user_id);

-- name: EraseOldHandles :exec
DELETE FROM users.old_handles WHERE user_id = sqlc.arg(user_id);

-- name: ExportUser :one
SELECT jsonb_build_object(
    'profile', (SELECT jsonb_build_object('id', u.id, 'handle', u.handle, 'display_name', u.display_name, 'bio', u.bio, 'link', u.link, 'created_at', u.created_at)
                FROM users.users u WHERE u.id = sqlc.arg(user_id)),
    'settings', (SELECT s.doc FROM users.settings s WHERE s.user_id = sqlc.arg(user_id)),
    'screen_time', (SELECT coalesce(jsonb_agg(jsonb_build_object('day', t.day, 'seconds', t.seconds) ORDER BY t.day), '[]') FROM users.screen_time t WHERE t.user_id = sqlc.arg(user_id)),
    'family', (SELECT coalesce(jsonb_agg(jsonb_build_object('teen_id', f.teen_id, 'parent_id', f.parent_id, 'controls', f.controls, 'since', f.created_at)), '[]')
               FROM users.family_links f WHERE f.teen_id = sqlc.arg(user_id) OR f.parent_id = sqlc.arg(user_id))
)::jsonb AS data;
