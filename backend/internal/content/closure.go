package content

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/content/store"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
)

// Erase deletes a closed account's playlists and videos, files included
// (ADR 0066). Rows of videos stay, empty, because other people's comments,
// saves and Duets point at them.
func Erase(ctx context.Context, tx pgx.Tx, user uuid.UUID) error {
	q := store.New(tx)
	ids, err := q.EraseVideos(ctx, user)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := events.Write(ctx, tx, events.Event{Subject: events.SubjectVideoRemoved, Payload: map[string]any{"video_id": id, "purge": true}}); err != nil {
			return err
		}
	}
	if err := q.ErasePlaylists(ctx, user); err != nil {
		return err
	}
	return q.EraseSoundTitles(ctx, user)
}

// Export returns what this module keeps about a user, as a JSON object. The
// caller checks who asks.
func Export(ctx context.Context, pool *pgxpool.Pool, user uuid.UUID) ([]byte, error) {
	return store.New(pool).ExportContent(ctx, user)
}
