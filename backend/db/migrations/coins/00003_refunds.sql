-- +goose Up
-- Refunds and chargebacks (ADR 0036). A reversed purchase takes its coins
-- back; coins already spent on gifts still on hold are clawed back from
-- the creator, and anything left becomes a negative wallet that the next
-- purchase pays off first.
ALTER TABLE coins.purchases DROP CONSTRAINT purchases_status_check;
ALTER TABLE coins.purchases ADD CONSTRAINT purchases_status_check
    CHECK (status IN ('pending', 'completed', 'failed', 'refunded', 'charged_back'));
ALTER TABLE coins.purchases ADD COLUMN reversed_at timestamptz;

ALTER TABLE coins.transactions DROP CONSTRAINT transactions_kind_check;
ALTER TABLE coins.transactions ADD CONSTRAINT transactions_kind_check
    CHECK (kind IN ('purchase', 'gift_sent', 'refund', 'chargeback', 'gift_reversed', 'adjustment'));

-- Coins of a gift taken back from the creator before its hold ended.
ALTER TABLE coins.gift_sends ADD COLUMN reversed_coins bigint NOT NULL DEFAULT 0;
ALTER TABLE coins.gift_sends ADD CONSTRAINT gift_sends_reversed_check CHECK (reversed_coins BETWEEN 0 AND coins);
CREATE INDEX gift_sends_sender_held_idx ON coins.gift_sends (sender_id, created_at DESC) WHERE released_at IS NULL;

-- +goose Down
DROP INDEX coins.gift_sends_sender_held_idx;
ALTER TABLE coins.gift_sends DROP CONSTRAINT gift_sends_reversed_check;
ALTER TABLE coins.gift_sends DROP COLUMN reversed_coins;
ALTER TABLE coins.transactions DROP CONSTRAINT transactions_kind_check;
ALTER TABLE coins.transactions ADD CONSTRAINT transactions_kind_check
    CHECK (kind IN ('purchase', 'gift_sent', 'refund', 'adjustment'));
ALTER TABLE coins.purchases DROP COLUMN reversed_at;
ALTER TABLE coins.purchases DROP CONSTRAINT purchases_status_check;
ALTER TABLE coins.purchases ADD CONSTRAINT purchases_status_check
    CHECK (status IN ('pending', 'completed', 'failed'));
