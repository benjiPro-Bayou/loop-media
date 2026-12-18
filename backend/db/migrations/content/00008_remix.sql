-- +goose Up
-- Duet and Stitch (ADR 0047): the video this one answers, and how the
-- media worker joins them (kind, layout, swap, stitch length).
ALTER TABLE content.videos
    ADD COLUMN remix_of uuid REFERENCES content.videos (id) ON DELETE SET NULL,
    ADD COLUMN remix jsonb;
CREATE INDEX videos_remix_of_idx ON content.videos (remix_of) WHERE remix_of IS NOT NULL;

-- +goose Down
DROP INDEX content.videos_remix_of_idx;
ALTER TABLE content.videos DROP COLUMN remix, DROP COLUMN remix_of;
