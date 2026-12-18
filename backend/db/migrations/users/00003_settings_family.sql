-- +goose Up
-- Account settings kept on the server (ADR 0042): privacy, notifications,
-- content preferences, interests and screen-time limits, one JSON document
-- per user validated by core-api. Missing keys take their defaults.
CREATE TABLE users.settings (
    user_id    uuid PRIMARY KEY REFERENCES users.users (id),
    doc        jsonb       NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- Screen time: seconds in the app per UTC day, reported by the phone.
CREATE TABLE users.screen_time (
    user_id uuid    NOT NULL REFERENCES users.users (id),
    day     date    NOT NULL,
    seconds integer NOT NULL CHECK (seconds BETWEEN 0 AND 86400),
    PRIMARY KEY (user_id, day)
);

-- Family pairing: a parent's one-time code, and the links it made. A teen
-- has at most one parent; the parent's controls override the teen's
-- settings.
CREATE TABLE users.family_invites (
    code_hash  text PRIMARY KEY,                -- sha256 hex of the code
    parent_id  uuid        NOT NULL REFERENCES users.users (id),
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX family_invites_parent_idx ON users.family_invites (parent_id);

CREATE TABLE users.family_links (
    teen_id    uuid PRIMARY KEY REFERENCES users.users (id),
    parent_id  uuid        NOT NULL REFERENCES users.users (id),
    controls   jsonb       NOT NULL DEFAULT '{}',
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK (teen_id <> parent_id)
);
CREATE INDEX family_links_parent_idx ON users.family_links (parent_id, created_at);

-- +goose Down
DROP TABLE users.family_links;
DROP TABLE users.family_invites;
DROP TABLE users.screen_time;
DROP TABLE users.settings;
