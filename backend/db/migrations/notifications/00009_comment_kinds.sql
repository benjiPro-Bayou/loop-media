-- +goose Up
-- Replies to your comment (ADR 0059) and gifts for it (ADR 0060).
ALTER TABLE notifications.notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE notifications.notifications ADD CONSTRAINT notifications_kind_check
    CHECK (kind IN ('follow', 'like', 'comment', 'report_decided', 'upload_rejected', 'support_reply',
                    'account_action', 'video_removed', 'appeal_decided', 'mention', 'comment_reply', 'comment_gift'));

-- +goose Down
DELETE FROM notifications.notifications WHERE kind IN ('comment_reply', 'comment_gift');
ALTER TABLE notifications.notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE notifications.notifications ADD CONSTRAINT notifications_kind_check
    CHECK (kind IN ('follow', 'like', 'comment', 'report_decided', 'upload_rejected', 'support_reply',
                    'account_action', 'video_removed', 'appeal_decided', 'mention'));
