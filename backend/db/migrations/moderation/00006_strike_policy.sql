-- +goose Up
-- Strike policy (OQ-U2 default, ADR 0022): a strike an appeal overturns is
-- voided and stops counting; a removal keeps the strike it gave.
ALTER TABLE moderation.account_actions ADD COLUMN voided_at timestamptz;
ALTER TABLE moderation.video_removals ADD COLUMN strike_action_id uuid;

-- +goose Down
ALTER TABLE moderation.video_removals DROP COLUMN strike_action_id;
ALTER TABLE moderation.account_actions DROP COLUMN voided_at;
