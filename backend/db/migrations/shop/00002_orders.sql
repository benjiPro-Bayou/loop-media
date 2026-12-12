-- +goose Up
-- Carts, orders and returns (ADR 0038). An order is one seller's items
-- from a buyer's cart, paid on the payment provider's checkout. The money
-- waits in escrow on the ledger until the order completes (ADR 0039).
CREATE TABLE shop.cart_items (
    user_id     uuid        NOT NULL,
    product_id  uuid        NOT NULL REFERENCES shop.products (id),
    quantity    integer     NOT NULL CHECK (quantity BETWEEN 1 AND 99),
    added_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, product_id)
);

CREATE TABLE shop.orders (
    id               uuid PRIMARY KEY,
    buyer_id         uuid        NOT NULL,
    seller_id        uuid        NOT NULL REFERENCES shop.sellers (user_id),
    status           text        NOT NULL DEFAULT 'pending_payment' CHECK (status IN
                         ('pending_payment', 'paid', 'shipped', 'delivered', 'completed', 'cancelled', 'refunded')),
    currency         char(3)     NOT NULL,
    total_minor      bigint      NOT NULL CHECK (total_minor > 0),
    address          jsonb       NOT NULL,
    provider         text        NOT NULL,
    provider_ref     text,
    checkout_url     text,
    carrier          text,
    tracking_number  text,
    cancel_reason    text,
    created_at       timestamptz NOT NULL DEFAULT now(),
    paid_at          timestamptz,
    shipped_at       timestamptz,
    delivered_at     timestamptz,
    closed_at        timestamptz, -- completed, cancelled or refunded
    commission_minor bigint      CHECK (commission_minor >= 0), -- set when completed (settled)
    payout_minor     bigint      CHECK (payout_minor >= 0),
    UNIQUE (provider, provider_ref)
);
CREATE INDEX orders_buyer_idx ON shop.orders (buyer_id, created_at DESC, id DESC);
CREATE INDEX orders_seller_idx ON shop.orders (seller_id, created_at DESC, id DESC);
CREATE INDEX orders_open_idx ON shop.orders (status, created_at) WHERE status IN ('pending_payment', 'shipped', 'delivered');

CREATE TABLE shop.order_items (
    order_id     uuid    NOT NULL REFERENCES shop.orders (id),
    product_id   uuid    NOT NULL REFERENCES shop.products (id),
    title        text    NOT NULL,
    image        uuid,
    price_minor  bigint  NOT NULL CHECK (price_minor > 0),
    quantity     integer NOT NULL CHECK (quantity BETWEEN 1 AND 99),
    PRIMARY KEY (order_id, product_id)
);

CREATE TABLE shop.returns (
    order_id               uuid PRIMARY KEY REFERENCES shop.orders (id),
    status                 text        NOT NULL DEFAULT 'requested' CHECK (status IN ('requested', 'approved', 'declined', 'shipped_back', 'refunded')),
    reason                 text        NOT NULL CHECK (reason IN ('damaged', 'not_as_described', 'wrong_item', 'changed_mind', 'other')),
    details                text        NOT NULL DEFAULT '' CHECK (char_length(details) <= 1000),
    seller_note            text,
    carrier                text,
    tracking_number        text,
    created_at             timestamptz NOT NULL DEFAULT now(),
    updated_at             timestamptz NOT NULL DEFAULT now()
);

-- Provider webhooks already applied to orders, so a replay changes nothing.
CREATE TABLE shop.payment_events (
    provider     text        NOT NULL,
    event_id     text        NOT NULL,
    received_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (provider, event_id)
);

-- +goose Down
DROP TABLE shop.payment_events;
DROP TABLE shop.returns;
DROP TABLE shop.order_items;
DROP TABLE shop.orders;
DROP TABLE shop.cart_items;
