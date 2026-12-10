-- +goose Up
-- Indexes for the finance portal's lists (payouts, payees, journal).
CREATE INDEX payouts_created_idx ON payments.payouts (created_at DESC, id DESC);
CREATE INDEX payouts_status_idx ON payments.payouts (status, created_at DESC, id DESC);
CREATE INDEX payouts_payee_idx ON payments.payouts (payee_id, created_at DESC, id DESC);
CREATE INDEX journal_entries_created_idx ON payments.journal_entries (created_at DESC, id DESC);
CREATE INDEX accounts_code_idx ON payments.accounts (code, created_at DESC, id DESC);

-- +goose Down
DROP INDEX payments.accounts_code_idx;
DROP INDEX payments.journal_entries_created_idx;
DROP INDEX payments.payouts_payee_idx;
DROP INDEX payments.payouts_status_idx;
DROP INDEX payments.payouts_created_idx;
