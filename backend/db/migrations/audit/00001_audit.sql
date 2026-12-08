-- +goose Up
-- Append-only, hash-chained audit log for privileged actions (finance and
-- admin). The database, not the caller, assigns seq, occurred_at, prev_hash
-- and hash, so a client with INSERT rights cannot forge or reorder the chain.
--
-- hash = sha256(prev_hash || audit.canonical(row)); the first row chains from
-- 32 zero bytes. Inserts take a transaction-scoped advisory lock, so rows are
-- chained in commit order and seq has no gaps.
CREATE TABLE audit.events (
    seq           bigint      PRIMARY KEY,
    id            uuid        NOT NULL UNIQUE,
    occurred_at   timestamptz NOT NULL,
    actor_id      uuid,
    action        text        NOT NULL CHECK (action ~ '^[a-z][a-z0-9_.]{2,63}$'),
    subject_type  text        NOT NULL CHECK (subject_type ~ '^[a-z][a-z0-9_]{1,63}$'),
    subject_id    uuid        NOT NULL,
    details       jsonb       NOT NULL DEFAULT '{}'::jsonb,
    prev_hash     bytea       NOT NULL CHECK (octet_length(prev_hash) = 32),
    hash          bytea       NOT NULL CHECK (octet_length(hash) = 32)
);
CREATE INDEX events_subject_idx ON audit.events (subject_type, subject_id, seq);

-- Canonical, length-prefixed encoding of the hashed fields. Timestamps are
-- rendered in UTC with microseconds so the result does not depend on the
-- session TimeZone. internal/audit re-implements this to verify the chain.
-- +goose StatementBegin
CREATE FUNCTION audit.canonical(e audit.events) RETURNS text
LANGUAGE sql IMMUTABLE STRICT AS $$
    SELECT string_agg(octet_length(f)::text || ':' || f, ';' ORDER BY ord)
    FROM unnest(ARRAY[
        e.seq::text,
        e.id::text,
        to_char(e.occurred_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),
        coalesce(e.actor_id::text, ''),
        e.action,
        e.subject_type,
        e.subject_id::text,
        e.details::text
    ]) WITH ORDINALITY AS t(f, ord)
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION audit.chain() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    last audit.events;
BEGIN
    PERFORM pg_advisory_xact_lock(hashtextextended('audit.events', 0));
    SELECT * INTO last FROM audit.events ORDER BY seq DESC LIMIT 1;
    NEW.seq         := coalesce(last.seq, 0) + 1;
    NEW.occurred_at := clock_timestamp();
    NEW.prev_hash   := coalesce(last.hash, '\x0000000000000000000000000000000000000000000000000000000000000000'::bytea);
    NEW.hash        := sha256(NEW.prev_hash || convert_to(audit.canonical(NEW), 'UTF8'));
    RETURN NEW;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION audit.reject_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'audit rows are append-only (% on %)', TG_OP, TG_TABLE_NAME
        USING ERRCODE = 'restrict_violation';
END $$;
-- +goose StatementEnd

CREATE TRIGGER events_chain BEFORE INSERT ON audit.events
    FOR EACH ROW EXECUTE FUNCTION audit.chain();
CREATE TRIGGER events_append_only BEFORE UPDATE OR DELETE ON audit.events
    FOR EACH ROW EXECUTE FUNCTION audit.reject_change();
CREATE TRIGGER events_no_truncate BEFORE TRUNCATE ON audit.events
    FOR EACH STATEMENT EXECUTE FUNCTION audit.reject_change();

-- Belt and braces: the application role may only read and append.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'loop_app') THEN
        REVOKE UPDATE, DELETE, TRUNCATE ON audit.events FROM loop_app;
        GRANT SELECT, INSERT ON audit.events TO loop_app;
    END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE audit.events;
DROP FUNCTION audit.reject_change();
DROP FUNCTION audit.chain();
DROP FUNCTION audit.canonical(audit.events);
