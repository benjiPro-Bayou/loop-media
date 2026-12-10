-- +goose Up
-- The customer hears when support answers their ticket (helpdesk module,
-- event ticket.replied).
ALTER TABLE notifications.notifications ADD COLUMN ticket_id uuid;
ALTER TABLE notifications.notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE notifications.notifications ADD CONSTRAINT notifications_kind_check
    CHECK (kind IN ('follow', 'like', 'comment', 'report_decided', 'upload_rejected', 'support_reply'));

-- +goose Down
DELETE FROM notifications.notifications WHERE kind = 'support_reply';
ALTER TABLE notifications.notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE notifications.notifications ADD CONSTRAINT notifications_kind_check
    CHECK (kind IN ('follow', 'like', 'comment', 'report_decided', 'upload_rejected'));
ALTER TABLE notifications.notifications DROP COLUMN ticket_id;
