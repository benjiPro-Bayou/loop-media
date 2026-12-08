-- +goose Up
CREATE TYPE content.video_state AS ENUM
    ('awaiting_upload', 'uploaded', 'processing', 'published', 'rejected', 'removed');

CREATE TABLE content.videos (
    id                  uuid PRIMARY KEY,
    creator_id          uuid        NOT NULL,  -- users.users.id, no cross-module FK
    state               content.video_state NOT NULL,
    caption             text        NOT NULL DEFAULT '',
    content_type        text        NOT NULL,
    size_bytes          bigint      NOT NULL CHECK (size_bytes > 0),
    object_key          text        NOT NULL UNIQUE,
    created_at          timestamptz NOT NULL DEFAULT now(),
    uploaded_at         timestamptz,
    published_at        timestamptz
);
CREATE INDEX videos_published_idx ON content.videos (published_at DESC, id DESC) WHERE state = 'published';
CREATE INDEX videos_creator_idx ON content.videos (creator_id, created_at DESC);

-- +goose Down
DROP TABLE content.videos;
DROP TYPE content.video_state;
