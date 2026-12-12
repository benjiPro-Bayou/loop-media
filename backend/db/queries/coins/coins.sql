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

-- name: ListActiveGifts :many
SELECT * FROM coins.gifts WHERE active ORDER BY sort, coins;

-- name: GetGift :one
SELECT * FROM coins.gifts WHERE id = sqlc.arg(id);

-- name: LockCreatorTotals :one
INSERT INTO coins.creator_totals (creator_id) VALUES (sqlc.arg(creator_id))
ON CONFLICT (creator_id) DO UPDATE SET creator_id = EXCLUDED.creator_id
RETURNING *;

-- name: UpdateCreatorHeld :exec
UPDATE coins.creator_totals
SET gifts = gifts + 1, diamonds = sqlc.arg(diamonds), held_minor = sqlc.arg(held_minor), updated_at = now()
WHERE creator_id = sqlc.arg(creator_id);

-- name: UpdateCreatorReleased :exec
UPDATE coins.creator_totals
SET released_diamonds = sqlc.arg(released_diamonds), released_minor = sqlc.arg(released_minor), updated_at = now()
WHERE creator_id = sqlc.arg(creator_id);

-- name: GetCreatorTotals :one
SELECT * FROM coins.creator_totals WHERE creator_id = sqlc.arg(creator_id);

-- name: InsertGiftSend :one
INSERT INTO coins.gift_sends (id, sender_id, creator_id, stream_id, gift_id, count, coins, release_at)
VALUES (sqlc.arg(id), sqlc.arg(sender_id), sqlc.arg(creator_id), sqlc.arg(stream_id), sqlc.arg(gift_id), sqlc.arg(count), sqlc.arg(coins), sqlc.arg(release_at))
RETURNING *;

-- name: DueCreators :many
-- Creators with gifts whose hold has ended.
SELECT DISTINCT creator_id FROM coins.gift_sends
WHERE released_at IS NULL AND release_at <= sqlc.arg(now)
LIMIT sqlc.arg(row_limit);

-- name: ReleaseDueGifts :one
-- Marks a creator's due gifts released and returns their diamonds.
WITH released AS (
    UPDATE coins.gift_sends SET released_at = sqlc.arg(now)
    WHERE creator_id = sqlc.arg(creator_id) AND released_at IS NULL AND release_at <= sqlc.arg(now)
    RETURNING coins
)
SELECT COALESCE(sum(coins), 0)::bigint AS diamonds, count(*)::bigint AS gifts FROM released;

-- name: ListGiftsReceived :many
SELECT * FROM coins.gift_sends
WHERE creator_id = sqlc.arg(creator_id)
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (created_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: GiftTotals :one
-- Coins spent on gifts and diamonds earned, for finance.
SELECT COALESCE(sum(coins), 0)::bigint AS coins, count(*)::bigint AS gifts,
       COALESCE(sum(coins) FILTER (WHERE released_at IS NULL), 0)::bigint AS diamonds_on_hold
FROM coins.gift_sends;

-- name: ListUserPurchases :many
SELECT * FROM coins.purchases WHERE user_id = sqlc.arg(user_id)
ORDER BY created_at DESC, id DESC LIMIT sqlc.arg(row_limit);
