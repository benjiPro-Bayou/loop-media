package coins

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/coins/store"
)

// Export returns what this module keeps about a user, as a JSON object. The
// caller checks who asks.
func Export(ctx context.Context, pool *pgxpool.Pool, user uuid.UUID) ([]byte, error) {
	return store.New(pool).ExportCoins(ctx, user)
}
