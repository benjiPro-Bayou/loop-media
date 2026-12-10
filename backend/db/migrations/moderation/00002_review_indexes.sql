-- +goose Up
-- Case review lists every report on one target; the overview counts
-- decisions in the last 24 hours.
CREATE INDEX reports_target_idx ON moderation.reports (target_id, created_at DESC, id DESC);
CREATE INDEX reports_decided_idx ON moderation.reports (decided_at) WHERE decided_at IS NOT NULL;

-- +goose Down
DROP INDEX moderation.reports_decided_idx;
DROP INDEX moderation.reports_target_idx;
