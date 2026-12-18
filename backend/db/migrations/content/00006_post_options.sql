-- +goose Up
-- Post options (ADR 0045): who can watch, comments and Duet/Stitch on or
-- off, a location label, the cover frame and a scheduled publish time.
ALTER TYPE content.video_state ADD VALUE IF NOT EXISTS 'scheduled' AFTER 'in_review';
ALTER TABLE content.videos
    ADD COLUMN audience text NOT NULL DEFAULT 'everyone' CHECK (audience IN ('everyone', 'friends', 'only_me')),
    ADD COLUMN allow_comments boolean NOT NULL DEFAULT true,
    ADD COLUMN allow_duet boolean NOT NULL DEFAULT true,
    ADD COLUMN location text NOT NULL DEFAULT '' CHECK (char_length(location) <= 60),
    ADD COLUMN cover_ms integer CHECK (cover_ms >= 0),
    ADD COLUMN publish_at timestamptz;
CREATE INDEX videos_scheduled_idx ON content.videos (publish_at) WHERE publish_at IS NOT NULL;

-- +goose Down
UPDATE content.videos SET state = 'removed' WHERE state::text = 'scheduled';
DROP INDEX content.videos_scheduled_idx;
ALTER TABLE content.videos DROP COLUMN audience, DROP COLUMN allow_comments, DROP COLUMN allow_duet,
    DROP COLUMN location, DROP COLUMN cover_ms, DROP COLUMN publish_at;
