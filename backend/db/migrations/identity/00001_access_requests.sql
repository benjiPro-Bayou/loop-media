-- +goose Up
-- Staff access requests (ADR 0026). Granting a sensitive role (admin,
-- finance) needs a second administrator: the grant is stored here as
-- pending and applied in Keycloak only when someone else approves it.
-- Keycloak stays the source of truth for who holds which role.
CREATE TABLE identity.access_requests (
    id            uuid PRIMARY KEY,
    user_id       uuid        NOT NULL,
    username      text        NOT NULL CHECK (char_length(username) BETWEEN 1 AND 255),
    role          text        NOT NULL CHECK (role IN ('staff', 'admin', 'finance', 'moderator', 'support', 'ads')),
    reason        text        NOT NULL CHECK (char_length(reason) BETWEEN 1 AND 200),
    requested_by  uuid        NOT NULL,
    status        text        NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected')),
    decided_by    uuid,
    decision_note text        NOT NULL DEFAULT '' CHECK (char_length(decision_note) <= 200),
    created_at    timestamptz NOT NULL DEFAULT now(),
    decided_at    timestamptz,
    CHECK ((status = 'pending') = (decided_by IS NULL))
);
-- One pending request per user and role.
CREATE UNIQUE INDEX access_requests_one_pending_idx ON identity.access_requests (user_id, role) WHERE status = 'pending';
CREATE INDEX access_requests_status_idx ON identity.access_requests (status, created_at DESC, id DESC);

-- +goose Down
DROP TABLE identity.access_requests;
