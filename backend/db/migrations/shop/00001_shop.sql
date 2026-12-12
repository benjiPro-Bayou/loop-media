-- +goose Up
-- Shop (ADR 0037): sellers and their product catalogue. Orders, returns
-- and seller settlement come in later migrations.
CREATE TABLE shop.sellers (
    user_id      uuid PRIMARY KEY,
    name         text        NOT NULL CHECK (char_length(name) BETWEEN 2 AND 60),
    country      char(2)     NOT NULL CHECK (country ~ '^[A-Z]{2}$'),
    currency     char(3)     NOT NULL CHECK (currency IN ('USD', 'ETB')),
    status       text        NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected', 'suspended')),
    note         text, -- why rejected or suspended, shown to the seller
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    decided_at   timestamptz,
    decided_by   uuid
);
CREATE INDEX sellers_status_idx ON shop.sellers (status, created_at, user_id);

CREATE TABLE shop.products (
    id            uuid PRIMARY KEY,
    seller_id     uuid        NOT NULL REFERENCES shop.sellers (user_id),
    title         text        NOT NULL CHECK (char_length(title) BETWEEN 3 AND 120),
    description   text        NOT NULL DEFAULT '' CHECK (char_length(description) <= 4000),
    category      text        NOT NULL CHECK (category IN ('fashion', 'beauty', 'home', 'kitchen', 'electronics', 'sports', 'toys', 'books', 'crafts', 'other')),
    sku           text        CHECK (sku ~ '^[A-Za-z0-9._-]{1,40}$'),
    currency      char(3)     NOT NULL,
    price_minor   bigint      NOT NULL CHECK (price_minor BETWEEN 1 AND 100000000),
    stock         integer     NOT NULL DEFAULT 0 CHECK (stock BETWEEN 0 AND 1000000),
    images        uuid[]      NOT NULL DEFAULT '{}' CHECK (cardinality(images) <= 8),
    status        text        NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'in_review', 'live', 'rejected', 'removed', 'archived')),
    reject_reason text,
    sold          bigint      NOT NULL DEFAULT 0 CHECK (sold >= 0),
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    published_at  timestamptz
);
CREATE INDEX products_seller_idx ON shop.products (seller_id, created_at DESC, id DESC);
CREATE INDEX products_live_idx ON shop.products (published_at DESC, id DESC) WHERE status = 'live';
CREATE INDEX products_review_idx ON shop.products (updated_at, id) WHERE status = 'in_review';

-- +goose Down
DROP TABLE shop.products;
DROP TABLE shop.sellers;
