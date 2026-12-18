-- +goose Up
-- Child-safety cases (ADR 0054). One per upload that matched a known
-- child-abuse hash list. Trust and safety reports each case to a hotline
-- (NCMEC CyberTipline, IWF, or the national authority) and records the
-- reference, or dismisses a false match. Cases are never deleted.
CREATE TABLE moderation.safety_cases (
    id          uuid PRIMARY KEY,
    video_id    uuid        NOT NULL UNIQUE,
    creator_id  uuid        NOT NULL,
    source      text        NOT NULL CHECK (char_length(source) BETWEEN 1 AND 80),
    kind        text        NOT NULL CHECK (kind IN ('pdq', 'md5')),
    distance    int         NOT NULL CHECK (distance BETWEEN 0 AND 256),
    frame_ms    int         NOT NULL DEFAULT 0,
    status      text        NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'reported', 'dismissed')),
    hotline     text        NOT NULL DEFAULT '' CHECK (char_length(hotline) <= 80),
    reference   text        NOT NULL DEFAULT '' CHECK (char_length(reference) <= 120),
    note        text        NOT NULL DEFAULT '' CHECK (char_length(note) <= 500),
    decided_by  uuid,
    created_at  timestamptz NOT NULL DEFAULT now(),
    decided_at  timestamptz,
    CHECK ((status = 'open') = (decided_by IS NULL))
);
CREATE INDEX safety_cases_status_idx ON moderation.safety_cases (status, created_at DESC, id DESC);

-- +goose Down
DROP TABLE moderation.safety_cases;
