-- +goose Up
-- Videos taken down by a moderator (from a report or the content list),
-- so the creator can see why and appeal; a restore deletes the row.
CREATE TABLE moderation.video_removals (
    video_id    uuid PRIMARY KEY,
    creator_id  uuid        NOT NULL,
    reason      text        NOT NULL,
    actor_id    uuid        NOT NULL,
    removed_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX video_removals_creator_idx ON moderation.video_removals (creator_id, removed_at DESC);

-- Appeals (ADR 0023): a creator asks for a second review of a removed
-- video or of the restriction, suspension or ban on their account.
CREATE TABLE moderation.appeals (
    id              uuid PRIMARY KEY,
    appellant_id    uuid        NOT NULL,
    target_type     text        NOT NULL CHECK (target_type IN ('video', 'account')),
    target_id       uuid        NOT NULL,          -- the video, or the appellant's own account
    original_action text        NOT NULL,          -- removed, restricted, suspended, banned
    original_reason text        NOT NULL,
    original_actor  uuid        NOT NULL,          -- who took the action: may not decide the appeal
    statement       text        NOT NULL CHECK (char_length(statement) BETWEEN 1 AND 1000),
    status          text        NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'escalated', 'upheld', 'overturned')),
    reviewer_id     uuid,
    decision_note   text        NOT NULL DEFAULT '' CHECK (char_length(decision_note) <= 500),
    created_at      timestamptz NOT NULL DEFAULT now(),
    decided_at      timestamptz,
    CHECK ((status IN ('pending', 'escalated')) = (decided_at IS NULL))
);
CREATE UNIQUE INDEX appeals_one_open_idx ON moderation.appeals (appellant_id, target_type, target_id) WHERE status IN ('pending', 'escalated');
CREATE INDEX appeals_status_idx ON moderation.appeals (status, created_at, id);
CREATE INDEX appeals_appellant_idx ON moderation.appeals (appellant_id, created_at DESC);
CREATE INDEX appeals_reviewer_idx ON moderation.appeals (reviewer_id, decided_at DESC, id DESC) WHERE reviewer_id IS NOT NULL;
CREATE INDEX appeals_decided_idx ON moderation.appeals (decided_at) WHERE decided_at IS NOT NULL;

-- +goose Down
DROP TABLE moderation.appeals;
DROP TABLE moderation.video_removals;
