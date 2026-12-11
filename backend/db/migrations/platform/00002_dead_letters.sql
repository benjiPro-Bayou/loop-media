-- +goose Up
-- Events a consumer gave up on after events.MaxDeliver tries (ADR 0027).
-- Written by core-api's dead-letters consumer; administrators see and
-- replay them in the admin portal. One row per consumer and event: a
-- replayed event that fails again updates its row.
CREATE TABLE platform.dead_letters (
    id             uuid PRIMARY KEY,
    consumer       text        NOT NULL CHECK (consumer ~ '^[a-z0-9][a-z0-9_-]{0,62}$'),
    subject        text        NOT NULL CHECK (char_length(subject) BETWEEN 1 AND 200),
    event_id       uuid        NOT NULL,
    payload        jsonb       NOT NULL,
    error          text        NOT NULL CHECK (char_length(error) <= 2000),
    deliveries     integer     NOT NULL CHECK (deliveries > 0),
    failures       integer     NOT NULL DEFAULT 1 CHECK (failures > 0),
    first_failed_at timestamptz NOT NULL,
    last_failed_at timestamptz NOT NULL,
    status         text        NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'replayed', 'dismissed')),
    resolved_by    uuid,
    resolved_at    timestamptz,
    CHECK ((status = 'open') = (resolved_at IS NULL)),
    UNIQUE (consumer, event_id)
);
CREATE INDEX dead_letters_list_idx ON platform.dead_letters (status, last_failed_at DESC, id DESC);

-- +goose Down
DROP TABLE platform.dead_letters;
