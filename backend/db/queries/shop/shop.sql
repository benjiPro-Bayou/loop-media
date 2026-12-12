-- name: GetSeller :one
SELECT * FROM shop.sellers WHERE user_id = sqlc.arg(user_id);

-- name: UpsertSellerApplication :one
-- A new application, or a pending or rejected one changed: back to pending.
INSERT INTO shop.sellers (user_id, name, country, currency)
VALUES (sqlc.arg(user_id), sqlc.arg(name), sqlc.arg(country), sqlc.arg(currency))
ON CONFLICT (user_id) DO UPDATE
SET name = EXCLUDED.name, country = EXCLUDED.country, currency = EXCLUDED.currency,
    status = 'pending', note = NULL, updated_at = now()
WHERE shop.sellers.status IN ('pending', 'rejected')
RETURNING *;

-- name: RenameSeller :one
UPDATE shop.sellers SET name = sqlc.arg(name), updated_at = now()
WHERE user_id = sqlc.arg(user_id) AND status = 'approved'
RETURNING *;

-- name: DecideSeller :one
UPDATE shop.sellers
SET status = sqlc.arg(status), note = sqlc.narg(note), decided_at = now(), decided_by = sqlc.arg(decided_by), updated_at = now()
WHERE user_id = sqlc.arg(user_id)
RETURNING *;

-- name: ListSellers :many
SELECT * FROM shop.sellers
WHERE status = sqlc.arg(status)
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (created_at, user_id) > (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at, user_id
LIMIT sqlc.arg(row_limit);

-- name: InsertProduct :one
INSERT INTO shop.products (id, seller_id, title, description, category, sku, currency, price_minor, stock)
VALUES (sqlc.arg(id), sqlc.arg(seller_id), sqlc.arg(title), sqlc.arg(description), sqlc.arg(category), sqlc.narg(sku),
        sqlc.arg(currency), sqlc.arg(price_minor), sqlc.arg(stock))
RETURNING *;

-- name: GetProduct :one
SELECT * FROM shop.products WHERE id = sqlc.arg(id);

-- name: GetProductForUpdate :one
SELECT * FROM shop.products WHERE id = sqlc.arg(id) FOR UPDATE;

-- name: UpdateProduct :one
UPDATE shop.products
SET title = sqlc.arg(title), description = sqlc.arg(description), category = sqlc.arg(category), sku = sqlc.narg(sku),
    price_minor = sqlc.arg(price_minor), stock = sqlc.arg(stock), images = sqlc.arg(images)::uuid[],
    status = sqlc.arg(status), reject_reason = sqlc.narg(reject_reason), updated_at = now(),
    published_at = CASE WHEN sqlc.arg(status) = 'live' AND published_at IS NULL THEN now() ELSE published_at END
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: ListSellerProducts :many
SELECT * FROM shop.products
WHERE seller_id = sqlc.arg(seller_id)
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status)::text)
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (created_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: SellerProductCounts :one
SELECT count(*) FILTER (WHERE status = 'live')::bigint AS live,
       count(*) FILTER (WHERE status = 'draft')::bigint AS drafts,
       count(*) FILTER (WHERE status = 'in_review')::bigint AS in_review,
       count(*) FILTER (WHERE status IN ('rejected', 'removed') OR (status = 'live' AND stock <= 5))::bigint AS needs_attention
FROM shop.products WHERE seller_id = sqlc.arg(seller_id);

-- name: ListLiveProducts :many
-- The public catalogue, newest first. q matches title words.
SELECT p.* FROM shop.products p
JOIN shop.sellers s ON s.user_id = p.seller_id AND s.status = 'approved'
WHERE p.status = 'live'
  AND (sqlc.narg(category)::text IS NULL OR p.category = sqlc.narg(category)::text)
  AND (sqlc.narg(seller_id)::uuid IS NULL OR p.seller_id = sqlc.narg(seller_id)::uuid)
  AND (sqlc.narg(q)::text IS NULL OR p.title ILIKE '%' || sqlc.narg(q)::text || '%')
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (p.published_at, p.id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY p.published_at DESC, p.id DESC
LIMIT sqlc.arg(row_limit);

-- name: ListReviewProducts :many
SELECT * FROM shop.products
WHERE status = 'in_review'
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (updated_at, id) > (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY updated_at, id
LIMIT sqlc.arg(row_limit);

-- name: HideSellerProducts :exec
-- A suspended seller's live products leave the catalogue.
UPDATE shop.products SET status = 'removed', reject_reason = 'seller_suspended', updated_at = now()
WHERE seller_id = sqlc.arg(seller_id) AND status IN ('live', 'in_review');
