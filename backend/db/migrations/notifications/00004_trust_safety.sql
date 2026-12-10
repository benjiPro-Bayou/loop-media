-- +goose Up
-- Users hear about moderator actions on their account or videos and about
-- appeal outcomes (ADR 0023; events account.actioned, content.removed,
-- appeal.decided).
ALTER TABLE notifications.notifications ADD COLUMN appeal_id uuid;
ALTER TABLE notifications.notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE notifications.notifications ADD CONSTRAINT notifications_kind_check
    CHECK (kind IN ('follow', 'like', 'comment', 'report_decided', 'upload_rejected', 'support_reply',
                    'account_action', 'video_removed', 'appeal_decided'));

-- +goose Down
DELETE FROM notifications.notifications WHERE kind IN ('account_action', 'video_removed', 'appeal_decided');
ALTER TABLE notifications.notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE notifications.notifications ADD CONSTRAINT notifications_kind_check
    CHECK (kind IN ('follow', 'like', 'comment', 'report_decided', 'upload_rejected', 'support_reply'));
ALTER TABLE notifications.notifications DROP COLUMN appeal_id;
