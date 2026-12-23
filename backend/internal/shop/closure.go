package shop

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/shop/store"
)

// Erase deletes what this module keeps about a closed account (ADR 0066).
func Erase(ctx context.Context, tx pgx.Tx, user uuid.UUID) error {
	q := store.New(tx)
	for _, del := range []func(context.Context, uuid.UUID) error{
		q.EraseCart,
		q.ErasePins,
		q.EraseSeller,
		q.EraseProducts,
		q.EraseAddresses,
		q.EraseReturnDetails,
	} {
		if err := del(ctx, user); err != nil {
			return err
		}
	}
	return nil
}

// Export returns what this module keeps about a user, as a JSON object. The
// caller checks who asks.
func Export(ctx context.Context, pool *pgxpool.Pool, user uuid.UUID) ([]byte, error) {
	return store.New(pool).ExportShop(ctx, user)
}

// OpenOrders counts the user's orders, bought or sold, still under way.
func OpenOrders(ctx context.Context, pool *pgxpool.Pool, user uuid.UUID) (int64, error) {
	return store.New(pool).CountOpenOrders(ctx, user)
}

// SetAway takes a seller's products off sale while their account is
// closed, or puts them back.
func SetAway(ctx context.Context, tx pgx.Tx, user uuid.UUID, away bool) error {
	return store.New(tx).SetAway(ctx, store.SetAwayParams{UserID: user, Away: away})
}
