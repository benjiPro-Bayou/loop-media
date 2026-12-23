-- +goose Up
-- A seller who closed their account (ADR 0066): nothing of theirs is for
-- sale until they come back.
ALTER TABLE shop.sellers ADD COLUMN away boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE shop.sellers DROP COLUMN away;
