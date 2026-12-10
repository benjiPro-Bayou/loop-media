-- +goose Up
-- Ads operations (design board "Ops portals", O2 Ads ops; ADR 0019).
-- Advertisers are business accounts that ads ops verify (KYB); campaigns
-- promote a published video owned by the advertiser's Loop account, and
-- ads ops review each one before it can run. Users and videos live in
-- other modules: their ids are kept without cross-module keys.
CREATE TABLE ads.advertisers (
    id               uuid PRIMARY KEY,
    name             text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    category         text        NOT NULL CHECK (category IN ('beauty', 'electronics', 'entertainment', 'financial', 'food', 'gaming',
                                                             'health', 'retail', 'travel', 'other')),
    country          char(2)     NOT NULL CHECK (country ~ '^[A-Z]{2}$'),
    -- The advertiser's Loop account: its published videos can be promoted.
    account_id       uuid        NOT NULL,
    kyb_status       text        NOT NULL DEFAULT 'pending' CHECK (kyb_status IN ('pending', 'verified', 'rejected')),
    kyb_note         text        NOT NULL DEFAULT '' CHECK (char_length(kyb_note) <= 500),
    kyb_decided_by   uuid,
    kyb_decided_at   timestamptz,
    created_by       uuid        NOT NULL,
    created_at       timestamptz NOT NULL DEFAULT now(),
    UNIQUE (account_id)
);
CREATE INDEX advertisers_created_idx ON ads.advertisers (created_at DESC, id DESC);
CREATE INDEX advertisers_kyb_idx ON ads.advertisers (kyb_status, created_at, id);

CREATE TABLE ads.campaigns (
    id               uuid PRIMARY KEY,
    advertiser_id    uuid        NOT NULL REFERENCES ads.advertisers (id),
    name             text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    format           text        NOT NULL CHECK (format IN ('spark', 'in_feed')),
    video_id         uuid        NOT NULL,
    landing_url      text        NOT NULL CHECK (landing_url ~ '^https://' AND char_length(landing_url) <= 500),
    countries        text[]      NOT NULL CHECK (cardinality(countries) BETWEEN 1 AND 50),
    min_age          smallint    NOT NULL DEFAULT 18 CHECK (min_age BETWEEN 18 AND 99),
    currency         char(3)     NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    budget_minor     bigint      NOT NULL CHECK (budget_minor > 0),
    starts_on        date        NOT NULL,
    ends_on          date        NOT NULL,
    status           text        NOT NULL DEFAULT 'in_review' CHECK (status IN ('in_review', 'approved', 'rejected', 'paused')),
    review_reason    text        NOT NULL DEFAULT '' CHECK (char_length(review_reason) <= 80),
    review_note      text        NOT NULL DEFAULT '' CHECK (char_length(review_note) <= 500),
    reviewed_by      uuid,
    reviewed_at      timestamptz,
    created_by       uuid        NOT NULL,
    created_at       timestamptz NOT NULL DEFAULT now(),
    CHECK (ends_on >= starts_on)
);
CREATE INDEX campaigns_created_idx ON ads.campaigns (created_at DESC, id DESC);
CREATE INDEX campaigns_status_idx ON ads.campaigns (status, created_at, id);
CREATE INDEX campaigns_advertiser_idx ON ads.campaigns (advertiser_id, created_at DESC, id DESC);

-- +goose Down
DROP TABLE ads.campaigns;
DROP TABLE ads.advertisers;
