-- +goose Up
-- Followers-only streams (ADR 0020, open decisions doc): only the creator's
-- followers (and moderators) can watch.
ALTER TABLE live.streams ADD COLUMN followers_only boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE live.streams DROP COLUMN followers_only;
