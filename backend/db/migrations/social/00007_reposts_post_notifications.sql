-- +goose Up
-- Being told when someone you follow posts, and reposts (ADR 0067).
ALTER TABLE social.follows ADD COLUMN notify_posts boolean NOT NULL DEFAULT false;
CREATE INDEX follows_notify_idx ON social.follows (followee_id) WHERE notify_posts;

CREATE TABLE social.reposts (
    user_id    uuid        NOT NULL,
    video_id   uuid        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, video_id)
);
CREATE INDEX reposts_user_idx ON social.reposts (user_id, created_at DESC, video_id DESC);
CREATE INDEX reposts_video_idx ON social.reposts (video_id);

-- +goose Down
DROP TABLE social.reposts;
DROP INDEX social.follows_notify_idx;
ALTER TABLE social.follows DROP COLUMN notify_posts;
