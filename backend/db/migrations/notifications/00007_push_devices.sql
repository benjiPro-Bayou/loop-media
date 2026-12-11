-- +goose Up
-- Devices that receive push notifications (ADR 0031): one row per app
-- install, owned by the user signed in there. A token belongs to one
-- device at a time.
CREATE TABLE notifications.push_devices (
    id         uuid        PRIMARY KEY,
    user_id    uuid        NOT NULL,
    token      text        NOT NULL UNIQUE CHECK (char_length(token) BETWEEN 1 AND 4096),
    platform   text        NOT NULL CHECK (platform IN ('android', 'ios')),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX push_devices_user_idx ON notifications.push_devices (user_id, updated_at DESC);

-- +goose Down
DROP TABLE notifications.push_devices;
