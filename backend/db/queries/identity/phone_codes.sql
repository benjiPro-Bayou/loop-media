-- name: GetPhoneCodeForUpdate :one
SELECT * FROM identity.phone_codes WHERE phone = sqlc.arg(phone) FOR UPDATE;

-- name: UpsertPhoneCode :exec
INSERT INTO identity.phone_codes (phone, salt, code_hash, attempts, sends, window_start, sent_at, expires_at)
VALUES (sqlc.arg(phone), sqlc.arg(salt), sqlc.arg(code_hash), 0, sqlc.arg(sends), sqlc.arg(window_start), sqlc.arg(sent_at), sqlc.arg(expires_at))
ON CONFLICT (phone) DO UPDATE SET salt = EXCLUDED.salt, code_hash = EXCLUDED.code_hash, attempts = 0,
    sends = EXCLUDED.sends, window_start = EXCLUDED.window_start, sent_at = EXCLUDED.sent_at, expires_at = EXCLUDED.expires_at;

-- name: AddPhoneCodeAttempt :exec
UPDATE identity.phone_codes SET attempts = attempts + 1 WHERE phone = sqlc.arg(phone);

-- name: DeletePhoneCode :exec
DELETE FROM identity.phone_codes WHERE phone = sqlc.arg(phone);

-- name: PurgePhoneCodes :execrows
DELETE FROM identity.phone_codes WHERE expires_at < sqlc.arg(before) AND window_start < sqlc.arg(before);
