package moderation

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/moderation/store"
)

// Erase deletes what this module keeps about a closed account (ADR 0066).
func Erase(ctx context.Context, tx pgx.Tx, user uuid.UUID) error {
	q := store.New(tx)
	for _, del := range []func(context.Context, uuid.UUID) error{
		q.EraseReportDetails,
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
	return store.New(pool).ExportModeration(ctx, user)
}

// SafetyHold says whether a child-safety case (ADR 0054) needs the user's
// data kept as evidence.
func SafetyHold(ctx context.Context, tx pgx.Tx, user uuid.UUID) (bool, error) {
	return store.New(tx).SafetyHold(ctx, user)
}
