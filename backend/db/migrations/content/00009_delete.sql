-- +goose Up
-- Videos their creator deleted (ADR 0062). They are in state removed, but
-- a moderator cannot restore them. purged_at: the original file is gone too.
ALTER TABLE content.videos ADD COLUMN deleted_at timestamptz, ADD COLUMN purged_at timestamptz;
CREATE INDEX videos_deleted_idx ON content.videos (deleted_at) WHERE deleted_at IS NOT NULL AND purged_at IS NULL;

-- +goose Down
DROP INDEX content.videos_deleted_idx;
ALTER TABLE content.videos DROP COLUMN purged_at, DROP COLUMN deleted_at;
