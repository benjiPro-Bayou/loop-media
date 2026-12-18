-- +goose Up
-- Comment spam checks (ADR 0057) look up an author's recent comments.
CREATE INDEX comments_author_idx ON social.comments (author_id, created_at);

-- +goose Down
DROP INDEX social.comments_author_idx;
