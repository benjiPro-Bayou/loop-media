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
JOIN shop.sellers s ON s.user_id = p.seller_id AND s.status = 'approved' AND NOT s.away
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

-- name: SetCartItem :exec
INSERT INTO shop.cart_items (user_id, product_id, quantity) VALUES (sqlc.arg(user_id), sqlc.arg(product_id), sqlc.arg(quantity))
ON CONFLICT (user_id, product_id) DO UPDATE SET quantity = EXCLUDED.quantity;

-- name: RemoveCartItem :exec
DELETE FROM shop.cart_items WHERE user_id = sqlc.arg(user_id) AND product_id = sqlc.arg(product_id);

-- name: ListCart :many
SELECT c.quantity, c.added_at, sqlc.embed(p) FROM shop.cart_items c
JOIN shop.products p ON p.id = c.product_id
WHERE c.user_id = sqlc.arg(user_id)
ORDER BY c.added_at DESC, c.product_id;

-- name: CartForSellerForUpdate :many
-- The buyer's cart lines for one seller, products locked for the stock check.
SELECT c.quantity, sqlc.embed(p) FROM shop.cart_items c
JOIN shop.products p ON p.id = c.product_id
WHERE c.user_id = sqlc.arg(user_id) AND p.seller_id = sqlc.arg(seller_id)
ORDER BY p.id
FOR UPDATE OF p;

-- name: TakeStock :execrows
UPDATE shop.products SET stock = stock - sqlc.arg(quantity), updated_at = now()
WHERE id = sqlc.arg(id) AND stock >= sqlc.arg(quantity);

-- name: ReturnStock :exec
UPDATE shop.products SET stock = LEAST(stock + sqlc.arg(quantity), 1000000), updated_at = now() WHERE id = sqlc.arg(id);

-- name: AddSold :exec
UPDATE shop.products SET sold = sold + sqlc.arg(quantity) WHERE id = sqlc.arg(id);

-- name: ClearCartForOrder :exec
DELETE FROM shop.cart_items c USING shop.order_items i
WHERE i.order_id = sqlc.arg(order_id) AND c.user_id = sqlc.arg(user_id) AND c.product_id = i.product_id;

-- name: InsertOrder :one
INSERT INTO shop.orders (id, buyer_id, seller_id, currency, total_minor, address, provider)
VALUES (sqlc.arg(id), sqlc.arg(buyer_id), sqlc.arg(seller_id), sqlc.arg(currency), sqlc.arg(total_minor), sqlc.arg(address), sqlc.arg(provider))
RETURNING *;

-- name: InsertOrderItem :exec
INSERT INTO shop.order_items (order_id, product_id, title, image, price_minor, quantity)
VALUES (sqlc.arg(order_id), sqlc.arg(product_id), sqlc.arg(title), sqlc.narg(image), sqlc.arg(price_minor), sqlc.arg(quantity));

-- name: SetOrderCheckout :one
UPDATE shop.orders SET provider_ref = sqlc.arg(provider_ref), checkout_url = sqlc.narg(checkout_url)
WHERE id = sqlc.arg(id) RETURNING *;

-- name: GetOrder :one
SELECT * FROM shop.orders WHERE id = sqlc.arg(id);

-- name: GetOrderForUpdate :one
SELECT * FROM shop.orders WHERE id = sqlc.arg(id) FOR UPDATE;

-- name: GetOrderByRefForUpdate :one
SELECT * FROM shop.orders WHERE provider = sqlc.arg(provider) AND provider_ref = sqlc.arg(provider_ref) FOR UPDATE;

-- name: ListOrderItems :many
SELECT * FROM shop.order_items WHERE order_id = sqlc.arg(order_id) ORDER BY title, product_id;

-- name: UpdateOrderStatus :one
UPDATE shop.orders
SET status = sqlc.arg(status),
    carrier = COALESCE(sqlc.narg(carrier), carrier),
    tracking_number = COALESCE(sqlc.narg(tracking_number), tracking_number),
    cancel_reason = COALESCE(sqlc.narg(cancel_reason), cancel_reason),
    paid_at = CASE WHEN sqlc.arg(status) = 'paid' THEN now() ELSE paid_at END,
    shipped_at = CASE WHEN sqlc.arg(status) = 'shipped' THEN now() ELSE shipped_at END,
    delivered_at = CASE WHEN sqlc.arg(status) = 'delivered' THEN now() ELSE delivered_at END,
    closed_at = CASE WHEN sqlc.arg(status) IN ('completed', 'cancelled', 'refunded') THEN now() ELSE closed_at END
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: ListBuyerOrders :many
SELECT * FROM shop.orders
WHERE buyer_id = sqlc.arg(buyer_id)
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (created_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: ListSellerOrders :many
SELECT * FROM shop.orders
WHERE seller_id = sqlc.arg(seller_id) AND status <> 'pending_payment'
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status)::text)
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (created_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: StaleOrders :many
-- Unpaid orders past their checkout window.
SELECT id FROM shop.orders WHERE status = 'pending_payment' AND created_at < sqlc.arg(before) ORDER BY created_at LIMIT 500;

-- name: ShippedOrdersBefore :many
-- Shipped orders the buyer never confirmed: delivered automatically.
SELECT id FROM shop.orders WHERE status = 'shipped' AND shipped_at < sqlc.arg(before) ORDER BY shipped_at LIMIT 500;

-- name: InsertPaymentEvent :execrows
INSERT INTO shop.payment_events (provider, event_id) VALUES (sqlc.arg(provider), sqlc.arg(event_id)) ON CONFLICT DO NOTHING;

-- name: GetReturn :one
SELECT * FROM shop.returns WHERE order_id = sqlc.arg(order_id);

-- name: InsertReturn :one
INSERT INTO shop.returns (order_id, reason, details) VALUES (sqlc.arg(order_id), sqlc.arg(reason), sqlc.arg(details)) RETURNING *;

-- name: UpdateReturn :one
UPDATE shop.returns
SET status = sqlc.arg(status), seller_note = COALESCE(sqlc.narg(seller_note), seller_note),
    carrier = COALESCE(sqlc.narg(carrier), carrier), tracking_number = COALESCE(sqlc.narg(tracking_number), tracking_number), updated_at = now()
WHERE order_id = sqlc.arg(order_id)
RETURNING *;

-- name: SettleDueOrders :many
-- Delivered orders past the return window with no open return: the
-- seller is paid (ADR 0038).
SELECT o.id FROM shop.orders o
LEFT JOIN shop.returns r ON r.order_id = o.id
WHERE o.status = 'delivered' AND o.delivered_at < sqlc.arg(before) AND (r.order_id IS NULL OR r.status = 'declined')
ORDER BY o.delivered_at LIMIT 500;

-- name: CompleteOrder :one
UPDATE shop.orders
SET status = 'completed', commission_minor = sqlc.arg(commission_minor), payout_minor = sqlc.arg(payout_minor), closed_at = now()
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: SetPin :one
INSERT INTO shop.pins (target_type, target_id, product_id, seller_id)
VALUES (sqlc.arg(target_type), sqlc.arg(target_id), sqlc.arg(product_id), sqlc.arg(seller_id))
ON CONFLICT (target_type, target_id) DO UPDATE SET product_id = EXCLUDED.product_id, seller_id = EXCLUDED.seller_id, created_at = now()
RETURNING *;

-- name: GetPin :one
SELECT * FROM shop.pins WHERE target_type = sqlc.arg(target_type) AND target_id = sqlc.arg(target_id);

-- name: DeletePin :execrows
DELETE FROM shop.pins WHERE target_type = sqlc.arg(target_type) AND target_id = sqlc.arg(target_id);
