-- +goose Up
-- Comment gifts (ADR 0060): a creator rewards a comment on their video.
-- Same catalogue, wallet, hold and claw-back as LIVE gifts; creator_id is
-- whoever receives the gift, here the comment's author.
ALTER TABLE coins.gift_sends ALTER COLUMN stream_id DROP NOT NULL;
ALTER TABLE coins.gift_sends
    ADD COLUMN video_id   uuid,
    ADD COLUMN comment_id uuid,
    ADD CONSTRAINT gift_sends_target_check CHECK (
        (stream_id IS NOT NULL AND comment_id IS NULL AND video_id IS NULL)
        OR (stream_id IS NULL AND comment_id IS NOT NULL AND video_id IS NOT NULL));
CREATE INDEX gift_sends_comment_idx ON coins.gift_sends (comment_id) WHERE comment_id IS NOT NULL;

-- +goose Down
-- Refuses to run once comment gifts exist: they are money records.
ALTER TABLE coins.gift_sends ALTER COLUMN stream_id SET NOT NULL;
DROP INDEX coins.gift_sends_comment_idx;
ALTER TABLE coins.gift_sends DROP CONSTRAINT gift_sends_target_check;
ALTER TABLE coins.gift_sends DROP COLUMN comment_id, DROP COLUMN video_id;
