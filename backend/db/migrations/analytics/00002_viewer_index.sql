-- +goose Up
-- The For You feed (ADR 0056) asks which videos a viewer has watched lately.
CREATE INDEX video_views_viewer_idx ON analytics.video_views (viewer_id, viewed_at);

-- +goose Down
DROP INDEX analytics.video_views_viewer_idx;
