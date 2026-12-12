-- +goose Up
-- Coins (ADR 0034). Coin balances and the money paid for them live on the
-- payments ledger (coins as ledger currency XLC); these tables hold the
-- price list, purchases and the history a user sees.
CREATE TABLE coins.packs (
    id           uuid PRIMARY KEY,
    coins        bigint      NOT NULL CHECK (coins BETWEEN 1 AND 1000000),
    currency     char(3)     NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    price_minor  bigint      NOT NULL CHECK (price_minor > 0),
    active       boolean     NOT NULL DEFAULT true,
    created_by   uuid,
    created_at   timestamptz NOT NULL DEFAULT now(),
    retired_at   timestamptz
);
-- One active pack per size and currency.
CREATE UNIQUE INDEX packs_active_idx ON coins.packs (currency, coins) WHERE active;

-- Starting price list (USD), from the design (5,000 coins = 64.99 USD).
INSERT INTO coins.packs (id, coins, currency, price_minor) VALUES
    ('7c0a0001-0000-4000-8000-000000000070', 70,   'USD', 99),
    ('7c0a0001-0000-4000-8000-000000000350', 350,  'USD', 499),
    ('7c0a0001-0000-4000-8000-000000000700', 700,  'USD', 999),
    ('7c0a0001-0000-4000-8000-000000001400', 1400, 'USD', 1999),
    ('7c0a0001-0000-4000-8000-000000003500', 3500, 'USD', 4999),
    ('7c0a0001-0000-4000-8000-000000005000', 5000, 'USD', 6499);

-- Ethiopian birr (in santim), from 160.54 ETB per USD on 11 Dec 2026,
-- rounded to local price points. Finance changes prices with new packs.
INSERT INTO coins.packs (id, coins, currency, price_minor) VALUES
    ('7c0a0002-0000-4000-8000-000000000070', 70,   'ETB', 15900),
    ('7c0a0002-0000-4000-8000-000000000350', 350,  'ETB', 79900),
    ('7c0a0002-0000-4000-8000-000000000700', 700,  'ETB', 159900),
    ('7c0a0002-0000-4000-8000-000000001400', 1400, 'ETB', 319900),
    ('7c0a0002-0000-4000-8000-000000003500', 3500, 'ETB', 799900),
    ('7c0a0002-0000-4000-8000-000000005000', 5000, 'ETB', 1039900);

CREATE TABLE coins.purchases (
    id              uuid PRIMARY KEY,
    user_id         uuid        NOT NULL,
    pack_id         uuid        NOT NULL REFERENCES coins.packs (id),
    coins           bigint      NOT NULL CHECK (coins > 0),
    currency        char(3)     NOT NULL,
    price_minor     bigint      NOT NULL CHECK (price_minor > 0),
    provider        text        NOT NULL,
    provider_ref    text,
    checkout_url    text,
    status          text        NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'completed', 'failed')),
    failure_reason  text,
    created_at      timestamptz NOT NULL DEFAULT now(),
    completed_at    timestamptz,
    UNIQUE (provider, provider_ref)
);
CREATE INDEX purchases_user_idx ON coins.purchases (user_id, created_at DESC, id DESC);

-- What a user sees in their wallet history. The ledger is the source of
-- truth for balances; each row here matches one journal entry.
CREATE TABLE coins.transactions (
    id          uuid PRIMARY KEY,
    user_id     uuid        NOT NULL,
    kind        text        NOT NULL CHECK (kind IN ('purchase', 'gift_sent', 'refund', 'adjustment')),
    coins       bigint      NOT NULL CHECK (coins <> 0),
    reference   uuid        NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX transactions_user_idx ON coins.transactions (user_id, created_at DESC, id DESC);

-- Provider webhook events already handled, so a replay changes nothing.
CREATE TABLE coins.provider_events (
    provider     text        NOT NULL,
    event_id     text        NOT NULL,
    received_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (provider, event_id)
);

-- +goose Down
DROP TABLE coins.provider_events;
DROP TABLE coins.transactions;
DROP TABLE coins.purchases;
DROP TABLE coins.packs;
