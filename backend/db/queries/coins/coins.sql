-- name: ListActivePacks :many
SELECT * FROM coins.packs
WHERE active AND (sqlc.narg(currency)::text IS NULL OR currency = sqlc.narg(currency)::text)
ORDER BY currency, coins;

-- name: GetPack :one
SELECT * FROM coins.packs WHERE id = sqlc.arg(id);

-- name: InsertPack :one
INSERT INTO coins.packs (id, coins, currency, price_minor, created_by)
VALUES (sqlc.arg(id), sqlc.arg(coins), sqlc.arg(currency), sqlc.arg(price_minor), sqlc.arg(created_by))
RETURNING *;

-- name: RetirePack :one
UPDATE coins.packs SET active = false, retired_at = now()
WHERE id = sqlc.arg(id) AND active
RETURNING *;

-- name: InsertPurchase :one
INSERT INTO coins.purchases (id, user_id, pack_id, coins, currency, price_minor, provider)
VALUES (sqlc.arg(id), sqlc.arg(user_id), sqlc.arg(pack_id), sqlc.arg(coins), sqlc.arg(currency), sqlc.arg(price_minor), sqlc.arg(provider))
RETURNING *;

-- name: SetPurchaseCheckout :one
UPDATE coins.purchases SET provider_ref = sqlc.arg(provider_ref), checkout_url = sqlc.arg(checkout_url)
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: GetPurchase :one
SELECT * FROM coins.purchases WHERE id = sqlc.arg(id);

-- name: GetPurchaseByRefForUpdate :one
SELECT * FROM coins.purchases WHERE provider = sqlc.arg(provider) AND provider_ref = sqlc.arg(provider_ref) FOR UPDATE;

-- name: CompletePurchase :one
UPDATE coins.purchases SET status = 'completed', completed_at = now()
WHERE id = sqlc.arg(id) AND status = 'pending'
RETURNING *;

-- name: FailPurchase :one
UPDATE coins.purchases SET status = 'failed', failure_reason = sqlc.arg(failure_reason), completed_at = now()
WHERE id = sqlc.arg(id) AND status = 'pending'
RETURNING *;

-- name: InsertTransaction :exec
INSERT INTO coins.transactions (id, user_id, kind, coins, reference)
VALUES (sqlc.arg(id), sqlc.arg(user_id), sqlc.arg(kind), sqlc.arg(coins), sqlc.arg(reference));

-- name: ListTransactions :many
SELECT * FROM coins.transactions
WHERE user_id = sqlc.arg(user_id)
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (created_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: InsertProviderEvent :execrows
INSERT INTO coins.provider_events (provider, event_id) VALUES (sqlc.arg(provider), sqlc.arg(event_id))
ON CONFLICT DO NOTHING;

-- name: SalesByCurrency :many
-- Completed purchases per currency.
SELECT currency::text AS currency, count(*)::bigint AS purchases,
       COALESCE(sum(coins), 0)::bigint AS coins, COALESCE(sum(price_minor), 0)::bigint AS gross_minor
FROM coins.purchases WHERE status = 'completed'
GROUP BY currency ORDER BY currency;
