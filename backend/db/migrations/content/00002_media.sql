-- +goose Up
-- Media pipeline (ADR 0015). media_token makes a video's media folder URL
-- unguessable until core-api hands it out for a published video.
ALTER TABLE content.videos
    ADD COLUMN media_token   text NOT NULL DEFAULT replace(gen_random_uuid()::text, '-', ''),
    ADD COLUMN media_prefix  text,
    ADD COLUMN duration_ms   integer CHECK (duration_ms >= 0),
    ADD COLUMN width         integer CHECK (width > 0),
    ADD COLUMN height        integer CHECK (height > 0),
    ADD COLUMN reject_reason text;

-- +goose Down
ALTER TABLE content.videos
    DROP COLUMN reject_reason,
    DROP COLUMN height,
    DROP COLUMN width,
    DROP COLUMN duration_ms,
    DROP COLUMN media_prefix,
    DROP COLUMN media_token;
