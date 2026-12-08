-- +goose Up
-- Double-entry ledger. Postings are signed: debit positive, credit
-- negative. Every journal entry sums to zero per currency, and ledger rows
-- can never be updated or deleted.
CREATE TABLE payments.accounts (
    id          uuid PRIMARY KEY,
    code        text        NOT NULL,          -- e.g. payee_liability, payouts_in_transit
    owner_id    uuid,                          -- payee for payee accounts
    currency    char(3)     NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    created_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE NULLS NOT DISTINCT (code, owner_id, currency)
);

CREATE TABLE payments.journal_entries (
    id          uuid PRIMARY KEY,
    kind        text        NOT NULL,
    reference   uuid        NOT NULL,          -- business object, e.g. payout id
    created_by  uuid        NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE payments.postings (
    id                uuid PRIMARY KEY,
    journal_entry_id  uuid    NOT NULL REFERENCES payments.journal_entries (id),
    account_id        uuid    NOT NULL REFERENCES payments.accounts (id),
    amount_minor      bigint  NOT NULL CHECK (amount_minor <> 0),
    currency          char(3) NOT NULL
);
CREATE INDEX postings_account_idx ON payments.postings (account_id);
CREATE INDEX postings_journal_idx ON payments.postings (journal_entry_id);

-- +goose StatementBegin
CREATE FUNCTION payments.reject_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'ledger rows are append-only (% on %)', TG_OP, TG_TABLE_NAME
        USING ERRCODE = 'restrict_violation';
END $$;
-- +goose StatementEnd

CREATE TRIGGER journal_entries_append_only BEFORE UPDATE OR DELETE ON payments.journal_entries
    FOR EACH ROW EXECUTE FUNCTION payments.reject_change();
CREATE TRIGGER postings_append_only BEFORE UPDATE OR DELETE ON payments.postings
    FOR EACH ROW EXECUTE FUNCTION payments.reject_change();

-- +goose StatementBegin
CREATE FUNCTION payments.check_balanced() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM payments.postings
        WHERE journal_entry_id = NEW.journal_entry_id
        GROUP BY currency HAVING sum(amount_minor) <> 0
    ) THEN
        RAISE EXCEPTION 'journal entry % is not balanced', NEW.journal_entry_id
            USING ERRCODE = 'check_violation';
    END IF;
    IF (SELECT count(*) FROM payments.postings WHERE journal_entry_id = NEW.journal_entry_id) < 2 THEN
        RAISE EXCEPTION 'journal entry % needs at least two postings', NEW.journal_entry_id
            USING ERRCODE = 'check_violation';
    END IF;
    RETURN NULL;
END $$;
-- +goose StatementEnd

-- Checked at commit, after all postings of an entry are inserted.
CREATE CONSTRAINT TRIGGER postings_balanced AFTER INSERT ON payments.postings
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION payments.check_balanced();

CREATE TYPE payments.payout_status AS ENUM ('pending_approval', 'approved', 'sent', 'settled', 'failed');

CREATE TABLE payments.payouts (
    id            uuid PRIMARY KEY,
    payee_id      uuid        NOT NULL,
    currency      char(3)     NOT NULL,
    amount_minor  bigint      NOT NULL CHECK (amount_minor > 0),
    reference     text        NOT NULL,
    status        payments.payout_status NOT NULL,
    requested_by  uuid        NOT NULL,
    approved_by   uuid,
    created_at    timestamptz NOT NULL DEFAULT now(),
    approved_at   timestamptz,
    CHECK (approved_by IS NULL OR approved_by <> requested_by)   -- maker-checker
);

-- +goose Down
DROP TABLE payments.payouts;
DROP TYPE payments.payout_status;
DROP TRIGGER postings_balanced ON payments.postings;
DROP FUNCTION payments.check_balanced();
DROP TRIGGER postings_append_only ON payments.postings;
DROP TRIGGER journal_entries_append_only ON payments.journal_entries;
DROP FUNCTION payments.reject_change();
DROP TABLE payments.postings;
DROP TABLE payments.journal_entries;
DROP TABLE payments.accounts;
