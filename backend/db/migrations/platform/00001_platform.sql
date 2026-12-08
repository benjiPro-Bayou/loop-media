-- +goose Up
-- Shared infrastructure tables. Every module may INSERT into the outbox;
-- only the outbox relay reads it.
CREATE TABLE platform.outbox (
    id          uuid PRIMARY KEY,
    subject     text        NOT NULL,
    payload     jsonb       NOT NULL,
    created_at  timestamptz NOT NULL,
    sent_at     timestamptz
);
CREATE INDEX outbox_unsent_idx ON platform.outbox (created_at) WHERE sent_at IS NULL;

CREATE TABLE platform.idempotency_keys (
    scope                 text        NOT NULL,
    key                   text        NOT NULL,
    request_hash          text        NOT NULL,
    created_at            timestamptz NOT NULL,
    response_status       integer,
    response_content_type text,
    response_body         bytea,
    PRIMARY KEY (scope, key)
);

-- +goose Down
DROP TABLE platform.idempotency_keys;
DROP TABLE platform.outbox;
