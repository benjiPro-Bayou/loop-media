-- +goose Up
-- Camera look (ADR 0039): the filter, beauty and effect a creator picked.
-- The media worker bakes it into the renditions; NULL means none.
ALTER TABLE content.videos ADD COLUMN look jsonb;

-- +goose Down
ALTER TABLE content.videos DROP COLUMN look;
