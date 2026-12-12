-- +goose Up
-- Billing and categories (ADR 0019 "Billing and categories", ADR 0033):
-- prepaid balances topped up by bank transfer, credit lines set by finance
-- under maker-checker, campaign budgets reserved and recognised on the
-- payments ledger. Amounts on the ledger are the source of truth; the
-- campaign counters let the settle job work without reading it.
ALTER TABLE ads.advertisers DROP CONSTRAINT advertisers_category_check;
ALTER TABLE ads.advertisers ADD CONSTRAINT advertisers_category_check
    CHECK (category IN ('alcohol', 'beauty', 'electronics', 'entertainment', 'financial', 'food', 'gaming', 'health', 'retail', 'travel', 'other'));
-- Financial services must give a licence number; ads ops check it at KYB.
ALTER TABLE ads.advertisers ADD COLUMN licence_number text NOT NULL DEFAULT '' CHECK (char_length(licence_number) <= 60);

ALTER TABLE ads.campaigns
    ADD COLUMN reserved_minor bigint NOT NULL DEFAULT 0 CHECK (reserved_minor >= 0),
    ADD COLUMN spent_minor    bigint NOT NULL DEFAULT 0 CHECK (spent_minor >= 0),
    ADD CONSTRAINT campaigns_spend_within_budget CHECK (reserved_minor + spent_minor <= budget_minor);
CREATE INDEX campaigns_unsettled_idx ON ads.campaigns (ends_on) WHERE reserved_minor > 0;

CREATE TABLE ads.top_ups (
    id              uuid PRIMARY KEY,
    advertiser_id   uuid        NOT NULL REFERENCES ads.advertisers (id),
    currency        char(3)     NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    amount_minor    bigint      NOT NULL CHECK (amount_minor > 0),
    bank_reference  text        NOT NULL CHECK (char_length(bank_reference) BETWEEN 1 AND 80),
    recorded_by     uuid        NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX top_ups_advertiser_idx ON ads.top_ups (advertiser_id, created_at DESC);

CREATE TABLE ads.credit_limit_requests (
    id             uuid PRIMARY KEY,
    advertiser_id  uuid        NOT NULL REFERENCES ads.advertisers (id),
    currency       char(3)     NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    limit_minor    bigint      NOT NULL CHECK (limit_minor >= 0),
    status         text        NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved')),
    requested_by   uuid        NOT NULL,
    approved_by    uuid,
    created_at     timestamptz NOT NULL DEFAULT now(),
    approved_at    timestamptz,
    CHECK (approved_by IS NULL OR approved_by <> requested_by)   -- maker-checker
);
CREATE INDEX credit_limit_requests_status_idx ON ads.credit_limit_requests (status, created_at, id);
-- At most one pending request per advertiser and currency.
CREATE UNIQUE INDEX credit_limit_requests_pending_idx ON ads.credit_limit_requests (advertiser_id, currency) WHERE status = 'pending';

CREATE TABLE ads.credit_limits (
    advertiser_id  uuid        NOT NULL REFERENCES ads.advertisers (id),
    currency       char(3)     NOT NULL,
    limit_minor    bigint      NOT NULL CHECK (limit_minor >= 0),
    request_id     uuid        NOT NULL REFERENCES ads.credit_limit_requests (id),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (advertiser_id, currency)
);

-- +goose Down
DROP TABLE ads.credit_limits;
DROP TABLE ads.credit_limit_requests;
DROP TABLE ads.top_ups;
DROP INDEX ads.campaigns_unsettled_idx;
ALTER TABLE ads.campaigns DROP CONSTRAINT campaigns_spend_within_budget, DROP COLUMN spent_minor, DROP COLUMN reserved_minor;
ALTER TABLE ads.advertisers DROP COLUMN licence_number;
ALTER TABLE ads.advertisers DROP CONSTRAINT advertisers_category_check;
ALTER TABLE ads.advertisers ADD CONSTRAINT advertisers_category_check
    CHECK (category IN ('beauty', 'electronics', 'entertainment', 'financial', 'food', 'gaming', 'health', 'retail', 'travel', 'other'));
