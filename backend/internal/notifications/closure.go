package notifications

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benjipro-bayou/loop-media/backend/internal/notifications/store"
)

// Erase deletes what this module keeps about a closed account (ADR 0066).
func Erase(ctx context.Context, tx pgx.Tx, user uuid.UUID) error {
	q := store.New(tx)
	for _, del := range []func(context.Context, uuid.UUID) error{
		q.EraseNotifications,
		q.ErasePushDevices,
	} {
		if err := del(ctx, user); err != nil {
			return err
		}
	}
	return nil
}
