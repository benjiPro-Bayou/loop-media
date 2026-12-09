-- +goose Up
-- The admin audit trail pages newest first by (occurred_at, id).
CREATE INDEX events_trail_idx ON audit.events (occurred_at DESC, id DESC);
CREATE INDEX events_action_idx ON audit.events (action, occurred_at DESC, id DESC);

-- +goose Down
DROP INDEX audit.events_action_idx;
DROP INDEX audit.events_trail_idx;
