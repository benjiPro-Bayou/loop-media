-- +goose Up
-- @mentions in comments and captions reach the mentioned user's activity
-- (ADR 0042).
ALTER TABLE notifications.notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE notifications.notifications ADD CONSTRAINT notifications_kind_check
    CHECK (kind IN ('follow', 'like', 'comment', 'report_decided', 'upload_rejected', 'support_reply',
                    'account_action', 'video_removed', 'appeal_decided', 'mention'));

-- +goose Down
DELETE FROM notifications.notifications WHERE kind = 'mention';
ALTER TABLE notifications.notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE notifications.notifications ADD CONSTRAINT notifications_kind_check
    CHECK (kind IN ('follow', 'like', 'comment', 'report_decided', 'upload_rejected', 'support_reply',
                    'account_action', 'video_removed', 'appeal_decided'));
