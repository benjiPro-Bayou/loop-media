-- +goose Up
-- Account enforcement (ADR 0022). Every action a moderator takes on an
-- account is kept; account_standing holds the one in force (a reinstate
-- deletes it). A restriction or suspension may end on its own (until).
CREATE TABLE moderation.account_actions (
    id          uuid PRIMARY KEY,
    user_id     uuid        NOT NULL,
    action      text        NOT NULL CHECK (action IN ('restrict', 'suspend', 'ban', 'reinstate', 'strike')),
    reason      text        NOT NULL CHECK (char_length(reason) BETWEEN 1 AND 80),
    note        text        NOT NULL DEFAULT '' CHECK (char_length(note) <= 500),
    until       timestamptz,
    actor_id    uuid        NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    CHECK (until IS NULL OR action IN ('restrict', 'suspend'))
);
CREATE INDEX account_actions_user_idx ON moderation.account_actions (user_id, created_at DESC, id DESC);

CREATE TABLE moderation.account_standing (
    user_id     uuid PRIMARY KEY,
    status      text        NOT NULL CHECK (status IN ('restricted', 'suspended', 'banned')),
    reason      text        NOT NULL,
    until       timestamptz,
    action_id   uuid        NOT NULL,
    updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX account_standing_status_idx ON moderation.account_standing (status, updated_at DESC, user_id DESC);

-- +goose Down
DROP TABLE moderation.account_standing;
DROP TABLE moderation.account_actions;
