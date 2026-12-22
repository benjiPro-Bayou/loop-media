-- name: CountOpenOrders :one
-- Orders a closed account would leave hanging (ADR 0066).
SELECT count(*) FROM shop.orders
WHERE (buyer_id = sqlc.arg(user_id) OR seller_id = sqlc.arg(user_id)) AND status IN ('pending_payment', 'paid', 'shipped', 'delivered');

-- name: SetAway :exec
UPDATE shop.sellers SET away = sqlc.arg(away) WHERE user_id = sqlc.arg(user_id);

-- name: EraseCart :exec
DELETE FROM shop.cart_items WHERE user_id = sqlc.arg(user_id);

-- name: ErasePins :exec
DELETE FROM shop.pins WHERE seller_id = sqlc.arg(user_id);

-- name: EraseSeller :exec
UPDATE shop.sellers SET name = 'Closed shop', note = NULL, away = true, updated_at = now() WHERE user_id = sqlc.arg(user_id);

-- name: EraseProducts :exec
-- The rows stay: buyers' orders point at them.
UPDATE shop.products SET status = 'archived', updated_at = now() WHERE seller_id = sqlc.arg(user_id) AND status <> 'archived';

-- name: EraseAddresses :exec
-- Orders stay as accounts, without the buyer's name and address.
UPDATE shop.orders SET address = '{}', tracking_number = NULL WHERE buyer_id = sqlc.arg(user_id);

-- name: EraseReturnDetails :exec
UPDATE shop.returns r SET details = '', tracking_number = NULL FROM shop.orders o WHERE o.id = r.order_id AND o.buyer_id = sqlc.arg(user_id);

-- name: ExportShop :one
SELECT jsonb_build_object(
    'orders', (SELECT coalesce(jsonb_agg(jsonb_build_object('id', o.id, 'seller_id', o.seller_id, 'status', o.status, 'currency', o.currency, 'total_minor', o.total_minor, 'address', o.address, 'created_at', o.created_at,
                   'items', (SELECT coalesce(jsonb_agg(jsonb_build_object('title', i.title, 'price_minor', i.price_minor, 'quantity', i.quantity)), '[]') FROM shop.order_items i WHERE i.order_id = o.id)) ORDER BY o.created_at), '[]')
               FROM shop.orders o WHERE o.buyer_id = sqlc.arg(user_id)),
    'seller', (SELECT jsonb_build_object('name', s.name, 'country', s.country, 'status', s.status, 'since', s.created_at) FROM shop.sellers s WHERE s.user_id = sqlc.arg(user_id)),
    'products', (SELECT coalesce(jsonb_agg(jsonb_build_object('id', p.id, 'title', p.title, 'description', p.description, 'price_minor', p.price_minor, 'currency', p.currency, 'status', p.status, 'created_at', p.created_at) ORDER BY p.created_at), '[]')
                 FROM shop.products p WHERE p.seller_id = sqlc.arg(user_id))
)::jsonb AS data;
