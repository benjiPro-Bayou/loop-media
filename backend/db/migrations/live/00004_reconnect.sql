-- +goose Up
-- Reconnect grace (ADR 0048): when the encoder drops, the stream stays
-- LIVE for a short while so the phone can reconnect with the same key.
ALTER TABLE live.streams ADD COLUMN disconnected_at timestamptz;
CREATE INDEX streams_disconnected_idx ON live.streams (disconnected_at) WHERE status = 'live' AND disconnected_at IS NOT NULL;

-- +goose Down
DROP INDEX live.streams_disconnected_idx;
ALTER TABLE live.streams DROP COLUMN disconnected_at;
