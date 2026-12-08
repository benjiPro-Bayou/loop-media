-- +goose Up
CREATE TABLE social.comments (
    id          uuid PRIMARY KEY,
    video_id    uuid        NOT NULL,  -- content.videos.id, no cross-module FK
    author_id   uuid        NOT NULL,
    body        text        NOT NULL CHECK (char_length(body) BETWEEN 1 AND 2000),
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX comments_video_idx ON social.comments (video_id, created_at, id);

-- +goose Down
DROP TABLE social.comments;
