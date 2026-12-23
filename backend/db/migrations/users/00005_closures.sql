-- +goose Up
-- Accounts their owner closed (ADR 0066): deactivated until they come back,
-- or to be erased at erase_at. The row stays after erasure, so a token that
-- is still valid cannot bring the account back.
CREATE TABLE users.closures (
    user_id      uuid PRIMARY KEY REFERENCES users.users (id),
    kind         text        NOT NULL CHECK (kind IN ('deactivated', 'deletion')),
    requested_at timestamptz NOT NULL DEFAULT now(),
    erase_at     timestamptz,
    erased_at    timestamptz,
    CHECK ((kind = 'deletion') = (erase_at IS NOT NULL)),
    CHECK (erased_at IS NULL OR kind = 'deletion')
);
CREATE INDEX closures_due_idx ON users.closures (erase_at) WHERE erase_at IS NOT NULL AND erased_at IS NULL;

-- +goose Down
DROP TABLE users.closures;
