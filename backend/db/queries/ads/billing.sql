-- name: InsertTopUp :one
INSERT INTO ads.top_ups (id, advertiser_id, currency, amount_minor, bank_reference, recorded_by)
VALUES (sqlc.arg(id), sqlc.arg(advertiser_id), sqlc.arg(currency), sqlc.arg(amount_minor), sqlc.arg(bank_reference), sqlc.arg(recorded_by))
RETURNING *;

-- name: InsertCreditLimitRequest :one
INSERT INTO ads.credit_limit_requests (id, advertiser_id, currency, limit_minor, requested_by)
VALUES (sqlc.arg(id), sqlc.arg(advertiser_id), sqlc.arg(currency), sqlc.arg(limit_minor), sqlc.arg(requested_by))
ON CONFLICT (advertiser_id, currency) WHERE status = 'pending' DO NOTHING
RETURNING *;

-- name: GetCreditLimitRequestForUpdate :one
SELECT * FROM ads.credit_limit_requests WHERE id = sqlc.arg(id) FOR UPDATE;

-- name: ApproveCreditLimitRequest :one
UPDATE ads.credit_limit_requests SET status = 'approved', approved_by = sqlc.arg(approved_by), approved_at = now()
WHERE id = sqlc.arg(id) AND status = 'pending'
RETURNING *;

-- name: SetCreditLimit :exec
INSERT INTO ads.credit_limits (advertiser_id, currency, limit_minor, request_id)
VALUES (sqlc.arg(advertiser_id), sqlc.arg(currency), sqlc.arg(limit_minor), sqlc.arg(request_id))
ON CONFLICT (advertiser_id, currency) DO UPDATE
SET limit_minor = EXCLUDED.limit_minor, request_id = EXCLUDED.request_id, updated_at = now();

-- name: CreditLimit :one
SELECT COALESCE((SELECT limit_minor FROM ads.credit_limits WHERE advertiser_id = sqlc.arg(advertiser_id) AND currency = sqlc.arg(currency)), 0)::bigint AS limit_minor;

-- name: CreditLimits :many
SELECT * FROM ads.credit_limits WHERE advertiser_id = sqlc.arg(advertiser_id) ORDER BY currency;

-- name: PendingCreditLimitRequests :many
SELECT * FROM ads.credit_limit_requests WHERE advertiser_id = sqlc.arg(advertiser_id) AND status = 'pending' ORDER BY currency;

-- name: ListCreditLimitRequests :many
SELECT * FROM ads.credit_limit_requests
WHERE status = sqlc.arg(status)
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (created_at, id) > (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at, id
LIMIT sqlc.arg(row_limit);

-- name: BillingCurrencies :many
-- Currencies the advertiser has money, a limit or campaigns in.
SELECT DISTINCT x.currency::text AS currency FROM (
    SELECT t.currency FROM ads.top_ups t WHERE t.advertiser_id = $1
    UNION ALL SELECT l.currency FROM ads.credit_limits l WHERE l.advertiser_id = $1
    UNION ALL SELECT c.currency FROM ads.campaigns c WHERE c.advertiser_id = $1
) x
ORDER BY 1;

-- name: ReservedByCurrency :one
SELECT COALESCE(sum(reserved_minor), 0)::bigint AS reserved, COALESCE(sum(spent_minor), 0)::bigint AS spent
FROM ads.campaigns WHERE advertiser_id = sqlc.arg(advertiser_id) AND currency = sqlc.arg(currency);

-- name: SetCampaignMoney :exec
UPDATE ads.campaigns SET reserved_minor = sqlc.arg(reserved_minor), spent_minor = sqlc.arg(spent_minor)
WHERE id = sqlc.arg(id);

-- name: EndedReservedCampaigns :many
-- Campaigns past their last day that still hold a reserve, oldest first.
SELECT * FROM ads.campaigns
WHERE reserved_minor > 0 AND ends_on < sqlc.arg(today)::date
ORDER BY ends_on, id
LIMIT sqlc.arg(row_limit)
FOR UPDATE SKIP LOCKED;
