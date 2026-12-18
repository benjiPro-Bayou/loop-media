-- +goose Up
-- Edit screen and camera (ADR 0046): trim, speed, voice effect, text,
-- stickers and captions, and the duration and background of photo and
-- text posts. The media worker applies it.
ALTER TABLE content.videos ADD COLUMN edit jsonb;

-- +goose Down
ALTER TABLE content.videos DROP COLUMN edit;
