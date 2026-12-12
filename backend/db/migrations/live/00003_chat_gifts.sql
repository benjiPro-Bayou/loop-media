-- +goose Up
-- LIVE gifts (ADR 0035) show in the stream's chat, so every viewer sees
-- them. The coins module records the money; these columns only describe
-- the gift for the chat line.
ALTER TABLE live.chat_messages
    ADD COLUMN gift_id    uuid,
    ADD COLUMN gift_name  text   CHECK (gift_name IS NULL OR char_length(gift_name) BETWEEN 1 AND 40),
    ADD COLUMN gift_icon  text   CHECK (gift_icon IS NULL OR char_length(gift_icon) BETWEEN 1 AND 40),
    ADD COLUMN gift_coins bigint CHECK (gift_coins IS NULL OR gift_coins > 0),
    ADD COLUMN gift_count integer CHECK (gift_count IS NULL OR gift_count BETWEEN 1 AND 99),
    ADD CONSTRAINT chat_gift_complete CHECK ((gift_id IS NULL) = (gift_name IS NULL)
        AND (gift_id IS NULL) = (gift_icon IS NULL) AND (gift_id IS NULL) = (gift_coins IS NULL) AND (gift_id IS NULL) = (gift_count IS NULL));

-- +goose Down
ALTER TABLE live.chat_messages DROP CONSTRAINT chat_gift_complete,
    DROP COLUMN gift_count, DROP COLUMN gift_coins, DROP COLUMN gift_icon, DROP COLUMN gift_name, DROP COLUMN gift_id;
