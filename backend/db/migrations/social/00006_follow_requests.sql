-- +goose Up
-- Requests to follow a private account, until its owner answers (ADR 0063).
CREATE TABLE social.follow_requests (
    follower_id uuid        NOT NULL,
    followee_id uuid        NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (follower_id, followee_id),
    CHECK (follower_id <> followee_id)
);
CREATE INDEX follow_requests_followee_time_idx ON social.follow_requests (followee_id, created_at DESC, follower_id DESC);

-- +goose Down
DROP TABLE social.follow_requests;
