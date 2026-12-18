-- +goose Up
-- Phone sign-up codes (ADR 0052). One row per phone number being signed
-- up: the salted hash of the current 6-digit code, never the code. Sends
-- are counted per rolling hour to stop SMS pumping; wrong guesses are
-- counted per code.
CREATE TABLE identity.phone_codes (
    phone        text        PRIMARY KEY CHECK (phone ~ '^\+[1-9][0-9]{7,14}$'),
    salt         bytea       NOT NULL,
    code_hash    bytea       NOT NULL,
    attempts     int         NOT NULL DEFAULT 0,
    sends        int         NOT NULL DEFAULT 1,
    window_start timestamptz NOT NULL DEFAULT now(),
    sent_at      timestamptz NOT NULL DEFAULT now(),
    expires_at   timestamptz NOT NULL
);
CREATE INDEX phone_codes_expires ON identity.phone_codes (expires_at);

-- +goose Down
DROP TABLE identity.phone_codes;
