-- +goose Up
-- User reports and their review. Target ids point into other schemas
-- without cross-module foreign keys.
CREATE TABLE moderation.reports (
    id              uuid PRIMARY KEY,
    reporter_id     uuid        NOT NULL,
    target_type     text        NOT NULL CHECK (target_type IN ('video', 'user', 'comment')),
    target_id       uuid        NOT NULL,
    reason          text        NOT NULL CHECK (char_length(reason) BETWEEN 1 AND 80),
    sub_reason      text        NOT NULL DEFAULT '' CHECK (char_length(sub_reason) <= 80),
    details         text        NOT NULL DEFAULT '' CHECK (char_length(details) <= 300),
    at_ms           integer     CHECK (at_ms >= 0),
    status          text        NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'action_taken', 'no_violation')),
    decided_by      uuid,
    decision_note   text        NOT NULL DEFAULT '' CHECK (char_length(decision_note) <= 500),
    created_at      timestamptz NOT NULL DEFAULT now(),
    decided_at      timestamptz,
    CHECK ((status = 'open') = (decided_by IS NULL))
);
CREATE INDEX reports_reporter_idx ON moderation.reports (reporter_id, created_at DESC, id DESC);
CREATE INDEX reports_status_idx ON moderation.reports (status, created_at, id);
-- One open report per reporter and target: repeats return the open one.
CREATE UNIQUE INDEX reports_one_open_idx ON moderation.reports (reporter_id, target_type, target_id) WHERE status = 'open';

-- +goose Down
DROP TABLE moderation.reports;
