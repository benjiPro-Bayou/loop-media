-- +goose Up
-- In-app notifications, written by the notifications consumer from
-- JetStream events. The ID is the source event's outbox ID, so a
-- redelivered event cannot notify twice.
CREATE TABLE notifications.notifications (
    id          uuid PRIMARY KEY,
    user_id     uuid        NOT NULL,  -- recipient (users.users.id, no cross-module FK)
    kind        text        NOT NULL CHECK (kind IN ('follow', 'like', 'comment', 'report_decided')),
    actor_id    uuid,                  -- who did it; NULL for report outcomes
    video_id    uuid,
    comment_id  uuid,
    report_id   uuid,
    status      text        NOT NULL DEFAULT '' CHECK (char_length(status) <= 40),
    created_at  timestamptz NOT NULL,
    read_at     timestamptz
);
CREATE INDEX notifications_user_idx ON notifications.notifications (user_id, created_at DESC, id DESC);
CREATE INDEX notifications_unread_idx ON notifications.notifications (user_id) WHERE read_at IS NULL;

-- +goose Down
DROP TABLE notifications.notifications;
