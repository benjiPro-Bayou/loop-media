-- +goose Up
-- Ad serving (OQ-A2/OQ-A3 defaults, ADR 0019): campaigns can exclude
-- hashtags they must not appear next to (brand safety), and each user sees
-- a campaign at most 3 times a day (frequency cap). Impressions are kept
-- 30 days.
ALTER TABLE ads.campaigns ADD COLUMN excluded_tags text[] NOT NULL DEFAULT '{}'
    CHECK (cardinality(excluded_tags) <= 20);
CREATE TABLE ads.impressions (
    campaign_id  uuid    NOT NULL REFERENCES ads.campaigns (id),
    user_id      uuid    NOT NULL,
    day          date    NOT NULL,
    served       integer NOT NULL DEFAULT 1 CHECK (served >= 1),
    PRIMARY KEY (campaign_id, user_id, day)
);
CREATE INDEX impressions_user_day_idx ON ads.impressions (user_id, day);
CREATE INDEX impressions_day_idx ON ads.impressions (day);

-- +goose Down
DROP TABLE ads.impressions;
ALTER TABLE ads.campaigns DROP COLUMN excluded_tags;
