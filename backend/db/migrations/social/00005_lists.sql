-- +goose Up
-- Newest-first lists of likes, saves, blocks and follows (ADR 0062).
CREATE INDEX likes_user_idx ON social.likes (user_id, created_at DESC, video_id DESC);
CREATE INDEX saves_user_idx ON social.saves (user_id, created_at DESC, video_id DESC);
CREATE INDEX follows_follower_time_idx ON social.follows (follower_id, created_at DESC, followee_id DESC);
CREATE INDEX follows_followee_time_idx ON social.follows (followee_id, created_at DESC, follower_id DESC);

-- +goose Down
DROP INDEX social.follows_followee_time_idx;
DROP INDEX social.follows_follower_time_idx;
DROP INDEX social.saves_user_idx;
DROP INDEX social.likes_user_idx;
