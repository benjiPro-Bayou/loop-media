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

-- name: ListPayouts :many
SELECT * FROM payments.payouts
WHERE (sqlc.narg(status)::payments.payout_status IS NULL OR status = sqlc.narg(status)::payments.payout_status)
  AND (sqlc.narg(payee_id)::uuid IS NULL OR payee_id = sqlc.narg(payee_id)::uuid)
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (created_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: BalancesByCode :many
-- Sum of postings per account code and currency (signed: debit positive).
SELECT a.code, a.currency, COALESCE(sum(p.amount_minor), 0)::bigint AS balance,
       count(DISTINCT a.owner_id) FILTER (WHERE a.owner_id IS NOT NULL)::bigint AS owners
FROM payments.accounts a
LEFT JOIN payments.postings p ON p.account_id = a.id
GROUP BY a.code, a.currency
ORDER BY a.code, a.currency;

-- name: PayoutTotals :many
SELECT currency, status::text AS status, count(*)::bigint AS n, sum(amount_minor)::bigint AS amount
FROM payments.payouts
WHERE status = 'pending_approval' OR created_at >= sqlc.arg(since)
GROUP BY currency, status
ORDER BY currency, status;

-- name: ListPayeeAccounts :many
-- Payee accounts with their balance and payouts awaiting approval.
SELECT a.id, a.owner_id, a.currency, a.created_at,
       COALESCE((SELECT sum(p.amount_minor) FROM payments.postings p WHERE p.account_id = a.id), 0)::bigint AS balance,
       COALESCE((SELECT sum(o.amount_minor) FROM payments.payouts o
                 WHERE o.payee_id = a.owner_id AND o.currency = a.currency AND o.status = 'pending_approval'), 0)::bigint AS pending,
       -- The Unix epoch when the payee has never had a payout.
       COALESCE((SELECT max(o.created_at) FROM payments.payouts o WHERE o.payee_id = a.owner_id AND o.currency = a.currency),
                'epoch'::timestamptz)::timestamptz AS last_payout_at
FROM payments.accounts a
WHERE a.code = 'payee_liability'
  AND (sqlc.narg(owner_id)::uuid IS NULL OR a.owner_id = sqlc.narg(owner_id)::uuid)
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (a.created_at, a.id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY a.created_at DESC, a.id DESC
LIMIT sqlc.arg(row_limit);

-- name: ListJournalEntries :many
SELECT * FROM payments.journal_entries
WHERE (sqlc.narg(reference)::uuid IS NULL OR reference = sqlc.narg(reference)::uuid)
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (created_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: PostingsForEntries :many
SELECT p.journal_entry_id, p.id, p.account_id, a.code, a.owner_id, p.amount_minor, p.currency
FROM payments.postings p JOIN payments.accounts a ON a.id = p.account_id
WHERE p.journal_entry_id = ANY(sqlc.arg(entry_ids)::uuid[])
ORDER BY p.journal_entry_id, p.amount_minor DESC, p.id;

-- name: OwnerAccountsForUpdate :many
-- Every account of one code and owner, locked, one per currency.
SELECT * FROM payments.accounts
WHERE code = sqlc.arg(code) AND owner_id = sqlc.arg(owner_id)
ORDER BY currency
FOR UPDATE;
