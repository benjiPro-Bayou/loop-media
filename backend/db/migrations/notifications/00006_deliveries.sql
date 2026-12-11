-- +goose Up
-- One row per event already delivered on an outside channel (email today,
-- push next), so a redelivered event is not sent twice (ADR 0030). Purged
-- with notifications after 90 days.
CREATE TABLE notifications.deliveries (
    event_id uuid        NOT NULL,
    channel  text        NOT NULL CHECK (channel IN ('email', 'push')),
    sent_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (event_id, channel)
);
CREATE INDEX deliveries_sent_idx ON notifications.deliveries (sent_at);

-- +goose Down
DROP TABLE notifications.deliveries;
