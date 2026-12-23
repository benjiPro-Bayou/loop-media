-- +goose Up
-- A request to follow a private account, and its approval (ADR 0063).
ALTER TABLE notifications.notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE notifications.notifications ADD CONSTRAINT notifications_kind_check
    CHECK (kind IN ('follow', 'like', 'comment', 'report_decided', 'upload_rejected', 'support_reply',
                    'account_action', 'video_removed', 'appeal_decided', 'mention', 'comment_reply', 'comment_gift',
                    'follow_request', 'follow_accepted'));

-- +goose Down
DELETE FROM notifications.notifications WHERE kind IN ('follow_request', 'follow_accepted');
ALTER TABLE notifications.notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE notifications.notifications ADD CONSTRAINT notifications_kind_check
    CHECK (kind IN ('follow', 'like', 'comment', 'report_decided', 'upload_rejected', 'support_reply',
                    'account_action', 'video_removed', 'appeal_decided', 'mention', 'comment_reply', 'comment_gift'));
