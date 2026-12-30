-- +goose Up
-- A profile photo and changing the username (ADR 0064). photo names the
-- file under media/profiles/<user id>/.
ALTER TABLE users.users
    ADD COLUMN photo             uuid,
    ADD COLUMN handle_changed_at timestamptz;

-- A username someone gave up stays theirs for a while, so nobody can pose
-- as them.
CREATE TABLE users.old_handles (
    handle     text PRIMARY KEY,
    user_id    uuid        NOT NULL REFERENCES users.users (id),
    held_until timestamptz NOT NULL
);

-- +goose Down
DROP TABLE users.old_handles;
ALTER TABLE users.users DROP COLUMN handle_changed_at, DROP COLUMN photo;
