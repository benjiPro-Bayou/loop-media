-- name: EnsureAccount :one
INSERT INTO payments.accounts (id, code, owner_id, currency)
VALUES (sqlc.arg(id), sqlc.arg(code), sqlc.narg(owner_id), sqlc.arg(currency))
ON CONFLICT (code, owner_id, currency) DO UPDATE SET code = EXCLUDED.code
RETURNING *;

-- name: LockAccount :one
SELECT * FROM payments.accounts WHERE id = sqlc.arg(id) FOR UPDATE;

-- name: AccountBalance :one
SELECT COALESCE(sum(amount_minor), 0)::bigint AS balance
FROM payments.postings WHERE account_id = sqlc.arg(account_id);

-- name: InsertJournalEntry :exec
INSERT INTO payments.journal_entries (id, kind, reference, created_by)
VALUES (sqlc.arg(id), sqlc.arg(kind), sqlc.arg(reference), sqlc.arg(created_by));

-- name: InsertPosting :exec
INSERT INTO payments.postings (id, journal_entry_id, account_id, amount_minor, currency)
VALUES (sqlc.arg(id), sqlc.arg(journal_entry_id), sqlc.arg(account_id), sqlc.arg(amount_minor), sqlc.arg(currency));

-- name: InsertPayout :one
INSERT INTO payments.payouts (id, payee_id, currency, amount_minor, reference, status, requested_by)
VALUES (sqlc.arg(id), sqlc.arg(payee_id), sqlc.arg(currency), sqlc.arg(amount_minor), sqlc.arg(reference), 'pending_approval', sqlc.arg(requested_by))
RETURNING *;

-- name: GetPayoutForUpdate :one
SELECT * FROM payments.payouts WHERE id = sqlc.arg(id) FOR UPDATE;

-- name: ApprovePayout :one
UPDATE payments.payouts SET status = 'approved', approved_by = sqlc.arg(approved_by), approved_at = now()
WHERE id = sqlc.arg(id) AND status = 'pending_approval'
RETURNING *;
