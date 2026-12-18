-- +goose Up
-- LIVE battles (ADR 0058): two hosts who are LIVE face off for a few
-- minutes; gifts sent to each side during the battle are its score.
CREATE TABLE live.battles (
    id              uuid PRIMARY KEY,
    inviter_stream  uuid        NOT NULL REFERENCES live.streams (id),
    invitee_stream  uuid        NOT NULL REFERENCES live.streams (id),
    inviter_id      uuid        NOT NULL,
    invitee_id      uuid        NOT NULL,
    status          text        NOT NULL DEFAULT 'invited'
                    CHECK (status IN ('invited', 'active', 'ended', 'declined', 'cancelled', 'expired')),
    duration_s      integer     NOT NULL CHECK (duration_s IN (60, 180, 300)),
    inviter_score   bigint      NOT NULL DEFAULT 0 CHECK (inviter_score >= 0),
    invitee_score   bigint      NOT NULL DEFAULT 0 CHECK (invitee_score >= 0),
    winner          text        CHECK (winner IN ('inviter', 'invitee', 'draw')),
    created_at      timestamptz NOT NULL DEFAULT now(),
    started_at      timestamptz,
    ends_at         timestamptz,
    ended_at        timestamptz,
    CHECK (inviter_stream <> invitee_stream),
    CHECK (status NOT IN ('active', 'ended') OR (started_at IS NOT NULL AND ends_at IS NOT NULL)),
    CHECK ((status = 'ended') = (winner IS NOT NULL))
);
-- A stream is in at most one open battle on each side; the service also
-- locks both streams so it is never in two at once.
CREATE UNIQUE INDEX battles_inviter_open_idx ON live.battles (inviter_stream) WHERE status IN ('invited', 'active');
CREATE UNIQUE INDEX battles_invitee_open_idx ON live.battles (invitee_stream) WHERE status IN ('invited', 'active');
CREATE INDEX battles_inviter_idx ON live.battles (inviter_stream, created_at DESC);
CREATE INDEX battles_invitee_idx ON live.battles (invitee_stream, created_at DESC);
CREATE INDEX battles_due_idx ON live.battles (ends_at) WHERE status = 'active';

-- +goose Down
DROP TABLE live.battles;
