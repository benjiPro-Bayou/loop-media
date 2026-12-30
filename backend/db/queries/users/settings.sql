-- name: GetSettings :one
SELECT doc FROM users.settings WHERE user_id = sqlc.arg(user_id);

-- name: PutSettings :exec
INSERT INTO users.settings (user_id, doc) VALUES (sqlc.arg(user_id), sqlc.arg(doc))
ON CONFLICT (user_id) DO UPDATE SET doc = excluded.doc, updated_at = now();

-- name: RecordScreenTime :exec
-- The phone sends its running total for the day; the larger total wins, so
-- a late or repeated report never lowers it.
INSERT INTO users.screen_time (user_id, day, seconds) VALUES (sqlc.arg(user_id), sqlc.arg(day), sqlc.arg(seconds))
ON CONFLICT (user_id, day) DO UPDATE SET seconds = greatest(users.screen_time.seconds, excluded.seconds);

-- name: ScreenTimeSince :many
SELECT day, seconds FROM users.screen_time
WHERE user_id = sqlc.arg(user_id) AND day >= sqlc.arg(since)::date
ORDER BY day;

-- name: PurgeScreenTimeBefore :execrows
DELETE FROM users.screen_time WHERE day < sqlc.arg(before)::date;

-- name: InsertFamilyInvite :exec
INSERT INTO users.family_invites (code_hash, parent_id, expires_at) VALUES (sqlc.arg(code_hash), sqlc.arg(parent_id), sqlc.arg(expires_at));

-- name: DeleteParentInvites :exec
DELETE FROM users.family_invites WHERE parent_id = sqlc.arg(parent_id) OR expires_at < now();

-- name: TakeFamilyInvite :one
-- Single use: the code is gone once redeemed.
DELETE FROM users.family_invites WHERE code_hash = sqlc.arg(code_hash) AND expires_at > now()
RETURNING parent_id;

-- name: InsertFamilyLink :one
INSERT INTO users.family_links (teen_id, parent_id) VALUES (sqlc.arg(teen_id), sqlc.arg(parent_id))
RETURNING *;

-- name: GetFamilyLink :one
SELECT * FROM users.family_links WHERE teen_id = sqlc.arg(teen_id);

-- name: IsFamilyParent :one
SELECT EXISTS (SELECT 1 FROM users.family_links WHERE parent_id = sqlc.arg(user_id));

-- name: CountFamilyTeens :one
SELECT count(*) FROM users.family_links WHERE parent_id = sqlc.arg(parent_id);

-- name: ListFamilyTeens :many
SELECT * FROM users.family_links WHERE parent_id = sqlc.arg(parent_id) ORDER BY created_at;

-- name: SetFamilyControls :one
UPDATE users.family_links SET controls = sqlc.arg(controls)
WHERE teen_id = sqlc.arg(teen_id) AND parent_id = sqlc.arg(parent_id)
RETURNING *;

-- name: DeleteFamilyLink :execrows
DELETE FROM users.family_links WHERE teen_id = sqlc.arg(teen_id) AND (parent_id = sqlc.arg(caller) OR teen_id = sqlc.arg(caller));

-- name: PrivateAmong :many
-- Those of the users whose account is private.
SELECT user_id FROM users.settings
WHERE user_id = ANY(sqlc.arg(user_ids)::uuid[]) AND (doc->'privacy'->>'private_account')::boolean;
