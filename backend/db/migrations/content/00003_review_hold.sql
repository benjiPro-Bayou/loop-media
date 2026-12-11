-- +goose Up
-- New-account hold (ADR 0015, OQ-M1 default): the first videos of a new
-- account wait in in_review until a moderator releases them.
ALTER TYPE content.video_state ADD VALUE IF NOT EXISTS 'in_review' AFTER 'processing';

-- +goose Down
-- Enum values cannot be dropped; held videos are taken down instead.
UPDATE content.videos SET state = 'removed' WHERE state::text = 'in_review';
