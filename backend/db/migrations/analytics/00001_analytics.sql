-- +goose Up
-- Creator analytics (ADR 0021). Views are recorded by the apps; likes,
-- comments and new followers are counted from events. One view counts per
-- viewer, video and 30-minute window; later reports in the same window only
-- raise the watch time. Ids point into other modules without cross-module
-- keys. Raw views are kept for 90 days (purged by core-api).
CREATE TABLE analytics.video_views (
    video_id    uuid        NOT NULL,
    creator_id  uuid        NOT NULL,
    viewer_id   uuid        NOT NULL,
    window_at   timestamptz NOT NULL,
    source      text        NOT NULL CHECK (source IN ('feed', 'profile', 'search', 'link', 'other')),
    watched_ms  integer     NOT NULL DEFAULT 0 CHECK (watched_ms BETWEEN 0 AND 3600000),
    viewed_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (video_id, viewer_id, window_at)
);
CREATE INDEX video_views_creator_idx ON analytics.video_views (creator_id, viewed_at);
CREATE INDEX video_views_viewed_idx ON analytics.video_views (viewed_at);

CREATE TABLE analytics.profile_views (
    profile_id  uuid        NOT NULL,
    viewer_id   uuid        NOT NULL,
    window_at   timestamptz NOT NULL,
    viewed_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (profile_id, viewer_id, window_at)
);
CREATE INDEX profile_views_profile_idx ON analytics.profile_views (profile_id, viewed_at);

-- Counted from events: one row per event (the event id makes redelivery
-- harmless).
CREATE TABLE analytics.engagements (
    event_id    uuid        PRIMARY KEY,
    creator_id  uuid        NOT NULL,
    kind        text        NOT NULL CHECK (kind IN ('like', 'comment', 'follow')),
    video_id    uuid,
    at          timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX engagements_creator_idx ON analytics.engagements (creator_id, at);

-- +goose Down
DROP TABLE analytics.engagements;
DROP TABLE analytics.profile_views;
DROP TABLE analytics.video_views;
