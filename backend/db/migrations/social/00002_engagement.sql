-- +goose Up
-- Follows, likes, saves and blocks. User and video ids point into the
-- users and content schemas without cross-module foreign keys.
CREATE TABLE social.follows (
    follower_id uuid        NOT NULL,
    followee_id uuid        NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (follower_id, followee_id),
    CHECK (follower_id <> followee_id)
);
CREATE INDEX follows_followee_idx ON social.follows (followee_id);

CREATE TABLE social.likes (
    user_id    uuid        NOT NULL,
    video_id   uuid        NOT NULL,
    creator_id uuid        NOT NULL,  -- video's creator, for profile like totals
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, video_id)
);
CREATE INDEX likes_video_idx ON social.likes (video_id);
CREATE INDEX likes_creator_idx ON social.likes (creator_id);

CREATE TABLE social.saves (
    user_id    uuid        NOT NULL,
    video_id   uuid        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, video_id)
);
CREATE INDEX saves_video_idx ON social.saves (video_id);

CREATE TABLE social.blocks (
    blocker_id uuid        NOT NULL,
    blocked_id uuid        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (blocker_id, blocked_id),
    CHECK (blocker_id <> blocked_id)
);
CREATE INDEX blocks_blocked_idx ON social.blocks (blocked_id);

-- +goose Down
DROP TABLE social.blocks;
DROP TABLE social.saves;
DROP TABLE social.likes;
DROP TABLE social.follows;
