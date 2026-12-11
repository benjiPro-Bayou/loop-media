-- name: InsertNotification :exec
INSERT INTO notifications.notifications (id, user_id, kind, actor_id, video_id, comment_id, report_id, ticket_id, appeal_id, status, created_at)
VALUES (sqlc.arg(id), sqlc.arg(user_id), sqlc.arg(kind), sqlc.narg(actor_id), sqlc.narg(video_id),
        sqlc.narg(comment_id), sqlc.narg(report_id), sqlc.narg(ticket_id), sqlc.narg(appeal_id), sqlc.arg(status), sqlc.arg(created_at))
ON CONFLICT (id) DO NOTHING;

-- name: ListNotifications :many
SELECT * FROM notifications.notifications
WHERE user_id = sqlc.arg(user_id)
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (created_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: CountUnread :one
SELECT count(*) FROM notifications.notifications WHERE user_id = sqlc.arg(user_id) AND read_at IS NULL;

-- name: MarkAllRead :execrows
UPDATE notifications.notifications SET read_at = now()
WHERE user_id = sqlc.arg(user_id) AND read_at IS NULL;

-- name: PurgeNotificationsBefore :execrows
DELETE FROM notifications.notifications WHERE created_at < sqlc.arg(before);

-- name: ClaimDelivery :execrows
INSERT INTO notifications.deliveries (event_id, channel) VALUES (sqlc.arg(event_id), sqlc.arg(channel))
ON CONFLICT DO NOTHING;

-- name: ReleaseDelivery :exec
DELETE FROM notifications.deliveries WHERE event_id = sqlc.arg(event_id) AND channel = sqlc.arg(channel);

-- name: PurgeDeliveriesBefore :execrows
DELETE FROM notifications.deliveries WHERE sent_at < sqlc.arg(before);
