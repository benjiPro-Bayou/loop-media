-- +goose Up
-- Comment tools (ADR 0059): replies one level deep, edits, likes, a pinned
-- comment per video, and deletion that keeps the row for a while so
-- moderators can still review what was reported.
ALTER TABLE social.comments
    ADD COLUMN parent_id   uuid REFERENCES social.comments (id) ON DELETE CASCADE,
    ADD COLUMN edited_at   timestamptz,
    ADD COLUMN deleted_at  timestamptz,
    ADD COLUMN deleted_by  uuid,
    -- Kept in step with comment_likes in the same transaction, for sorting.
    ADD COLUMN likes_count bigint NOT NULL DEFAULT 0 CHECK (likes_count >= 0);
CREATE INDEX comments_parent_idx ON social.comments (parent_id, created_at, id) WHERE parent_id IS NOT NULL;
CREATE INDEX comments_top_idx ON social.comments (video_id, likes_count DESC, created_at DESC, id DESC)
    WHERE parent_id IS NULL AND deleted_at IS NULL;
CREATE INDEX comments_deleted_idx ON social.comments (deleted_at) WHERE deleted_at IS NOT NULL;

CREATE TABLE social.comment_likes (
    comment_id uuid        NOT NULL REFERENCES social.comments (id) ON DELETE CASCADE,
    user_id    uuid        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (comment_id, user_id)
);

-- What a comment said before each edit, for moderators only.
CREATE TABLE social.comment_versions (
    comment_id  uuid        NOT NULL REFERENCES social.comments (id) ON DELETE CASCADE,
    replaced_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    body        text        NOT NULL,
    PRIMARY KEY (comment_id, replaced_at)
);
CREATE INDEX comment_versions_replaced_idx ON social.comment_versions (replaced_at);

CREATE TABLE social.comment_pins (
    video_id   uuid PRIMARY KEY,
    comment_id uuid        NOT NULL REFERENCES social.comments (id) ON DELETE CASCADE,
    pinned_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX comment_pins_comment_idx ON social.comment_pins (comment_id);

-- +goose Down
DROP TABLE social.comment_pins;
DROP TABLE social.comment_versions;
DROP TABLE social.comment_likes;
DELETE FROM social.comments WHERE deleted_at IS NOT NULL;
DROP INDEX social.comments_deleted_idx;
DROP INDEX social.comments_top_idx;
DROP INDEX social.comments_parent_idx;
ALTER TABLE social.comments DROP COLUMN likes_count, DROP COLUMN deleted_by, DROP COLUMN deleted_at,
    DROP COLUMN edited_at, DROP COLUMN parent_id;
