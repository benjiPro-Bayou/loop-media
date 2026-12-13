-- +goose Up
-- Profile extras shown on screens 16 and 17 (ADR 0041): a short bio and one
-- link. Both are public and pass the caption filter (ADR 0024).
ALTER TABLE users.users
    ADD COLUMN bio  text NOT NULL DEFAULT '' CHECK (char_length(bio) <= 80),
    ADD COLUMN link text CHECK (link IS NULL OR (char_length(link) <= 200 AND link ~ '^https://'));

-- +goose Down
ALTER TABLE users.users DROP COLUMN link, DROP COLUMN bio;
