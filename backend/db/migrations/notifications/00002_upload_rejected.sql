-- +goose Up
-- The creator hears when the media pipeline rejects an upload (ADR 0015).
ALTER TABLE notifications.notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE notifications.notifications ADD CONSTRAINT notifications_kind_check
    CHECK (kind IN ('follow', 'like', 'comment', 'report_decided', 'upload_rejected'));

-- +goose Down
DELETE FROM notifications.notifications WHERE kind = 'upload_rejected';
ALTER TABLE notifications.notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE notifications.notifications ADD CONSTRAINT notifications_kind_check
    CHECK (kind IN ('follow', 'like', 'comment', 'report_decided'));
