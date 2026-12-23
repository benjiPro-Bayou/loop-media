-- name: EraseNotifications :exec
-- To a closed account and about it (ADR 0066).
DELETE FROM notifications.notifications WHERE user_id = sqlc.arg(user_id) OR actor_id = sqlc.arg(user_id);

-- name: ErasePushDevices :exec
DELETE FROM notifications.push_devices WHERE user_id = sqlc.arg(user_id);
