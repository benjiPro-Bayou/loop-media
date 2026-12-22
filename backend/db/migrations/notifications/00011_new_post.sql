-- +goose Up
-- Someone the user asked to hear from posted a video (ADR 0067).
ALTER TABLE notifications.notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE notifications.notifications ADD CONSTRAINT notifications_kind_check
    CHECK (kind IN ('follow', 'like', 'comment', 'report_decided', 'upload_rejected', 'support_reply',
                    'account_action', 'video_removed', 'appeal_decided', 'mention', 'comment_reply', 'comment_gift',
                    'follow_request', 'follow_accepted', 'new_post'));

-- +goose Down
DELETE FROM notifications.notifications WHERE kind = 'new_post';
ALTER TABLE notifications.notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE notifications.notifications ADD CONSTRAINT notifications_kind_check
    CHECK (kind IN ('follow', 'like', 'comment', 'report_decided', 'upload_rejected', 'support_reply',
                    'account_action', 'video_removed', 'appeal_decided', 'mention', 'comment_reply', 'comment_gift',
                    'follow_request', 'follow_accepted'));
