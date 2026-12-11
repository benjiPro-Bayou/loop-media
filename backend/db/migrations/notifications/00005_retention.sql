-- +goose Up
-- Notifications are kept 90 days (ADR 0013, OQ-N2 default); the purge job
-- deletes by age.
CREATE INDEX notifications_created_idx ON notifications.notifications (created_at);

-- +goose Down
DROP INDEX notifications.notifications_created_idx;
