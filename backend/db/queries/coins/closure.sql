-- name: ExportCoins :one
-- Coin records are accounts and are kept (ADR 0066).
SELECT jsonb_build_object(
    'coin_transactions', (SELECT coalesce(jsonb_agg(jsonb_build_object('kind', t.kind, 'coins', t.coins, 'at', t.created_at) ORDER BY t.created_at), '[]')
                          FROM coins.transactions t WHERE t.user_id = sqlc.arg(user_id)),
    'coin_purchases', (SELECT coalesce(jsonb_agg(jsonb_build_object('coins', p.coins, 'currency', p.currency, 'price_minor', p.price_minor, 'status', p.status, 'at', p.created_at) ORDER BY p.created_at), '[]')
                       FROM coins.purchases p WHERE p.user_id = sqlc.arg(user_id)),
    'gifts_sent', (SELECT coalesce(jsonb_agg(jsonb_build_object('to', g.creator_id, 'coins', g.coins, 'count', g.count, 'at', g.created_at) ORDER BY g.created_at), '[]')
                   FROM coins.gift_sends g WHERE g.sender_id = sqlc.arg(user_id)),
    'gifts_received', (SELECT coalesce(jsonb_agg(jsonb_build_object('coins', h.coins, 'count', h.count, 'at', h.created_at) ORDER BY h.created_at), '[]')
                       FROM coins.gift_sends h WHERE h.creator_id = sqlc.arg(user_id))
)::jsonb AS data;
