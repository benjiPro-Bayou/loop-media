-- +goose Up
-- A seller pins one of their products on their own video or LIVE stream
-- (ADR 0038, "Pinned products"). One pin per video or stream.
CREATE TABLE shop.pins (
    target_type text        NOT NULL CHECK (target_type IN ('video', 'stream')),
    target_id   uuid        NOT NULL,
    product_id  uuid        NOT NULL REFERENCES shop.products (id),
    seller_id   uuid        NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (target_type, target_id)
);
CREATE INDEX pins_product_idx ON shop.pins (product_id);

-- +goose Down
DROP TABLE shop.pins;
