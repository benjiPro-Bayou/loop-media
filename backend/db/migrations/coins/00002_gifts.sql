-- +goose Up
-- LIVE gifts (ADR 0035). A gift spends the sender's coins and credits the
-- creator in diamonds (1 coin = 1 diamond); diamonds turn into money on
-- the ledger at the creator's share, held for a while before they become
-- the creator's payee balance.
CREATE TABLE coins.gifts (
    id          uuid PRIMARY KEY,
    name        text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 40),
    icon        text        NOT NULL CHECK (icon ~ '^[a-z0-9_]{1,40}$'), -- Material Symbols name
    coins       bigint      NOT NULL CHECK (coins BETWEEN 1 AND 1000000),
    sort        integer     NOT NULL DEFAULT 0,
    active      boolean     NOT NULL DEFAULT true,
    created_at  timestamptz NOT NULL DEFAULT now()
);

-- The design's gift sheet (Rose, Coffee, Star, Rocket) and two larger gifts.
INSERT INTO coins.gifts (id, name, icon, coins, sort) VALUES
    ('7c0a0003-0000-4000-8000-000000000001', 'Rose',   'local_florist', 1,   10),
    ('7c0a0003-0000-4000-8000-000000000005', 'Coffee', 'coffee',        5,   20),
    ('7c0a0003-0000-4000-8000-000000000020', 'Star',   'star',          20,  30),
    ('7c0a0003-0000-4000-8000-000000000099', 'Rocket', 'rocket_launch', 99,  40),
    ('7c0a0003-0000-4000-8000-000000000299', 'Crown',  'workspace_premium', 299, 50),
    ('7c0a0003-0000-4000-8000-000000000999', 'Galaxy', 'auto_awesome',  999, 60);

CREATE TABLE coins.gift_sends (
    id           uuid PRIMARY KEY,
    sender_id    uuid        NOT NULL,
    creator_id   uuid        NOT NULL CHECK (creator_id <> sender_id),
    stream_id    uuid        NOT NULL,
    gift_id      uuid        NOT NULL REFERENCES coins.gifts (id),
    count        integer     NOT NULL CHECK (count BETWEEN 1 AND 99),
    coins        bigint      NOT NULL CHECK (coins > 0),
    created_at   timestamptz NOT NULL DEFAULT now(),
    release_at   timestamptz NOT NULL,
    released_at  timestamptz
);
CREATE INDEX gift_sends_creator_idx ON coins.gift_sends (creator_id, created_at DESC, id DESC);
CREATE INDEX gift_sends_stream_idx ON coins.gift_sends (stream_id, created_at DESC);
CREATE INDEX gift_sends_due_idx ON coins.gift_sends (release_at) WHERE released_at IS NULL;

-- Running totals per creator, so money is always posted as the change in
-- floor(diamonds x share): no rounding drift however small each gift is.
CREATE TABLE coins.creator_totals (
    creator_id         uuid PRIMARY KEY,
    gifts              bigint      NOT NULL DEFAULT 0,
    diamonds           bigint      NOT NULL DEFAULT 0 CHECK (diamonds >= 0),
    held_minor         bigint      NOT NULL DEFAULT 0 CHECK (held_minor >= 0),
    released_diamonds  bigint      NOT NULL DEFAULT 0 CHECK (released_diamonds BETWEEN 0 AND diamonds),
    released_minor     bigint      NOT NULL DEFAULT 0 CHECK (released_minor BETWEEN 0 AND held_minor),
    updated_at         timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE coins.creator_totals;
DROP TABLE coins.gift_sends;
DROP TABLE coins.gifts;
