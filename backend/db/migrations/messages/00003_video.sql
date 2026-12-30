-- +goose Up
-- A video shared in a message (ADR 0067). The body stays, for apps that do
-- not know about shared videos.
ALTER TABLE messages.messages ADD COLUMN video_id uuid;

-- +goose Down
ALTER TABLE messages.messages DROP COLUMN video_id;
