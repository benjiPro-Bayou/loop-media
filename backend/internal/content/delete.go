package content

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/content/store"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/db"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// DeletedRetention is how long the original of a deleted video is kept,
// so an abuse report made just before can still be followed up.
const DeletedRetention = 30 * 24 * time.Hour

func (s *service) Delete(ctx context.Context, id uuid.UUID) error {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return err
	}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := s.q.WithTx(tx).DeleteOwnVideo(ctx, store.DeleteOwnVideoParams{ID: id, CreatorID: p.UserID}); err != nil {
			return err
		}
		_, err := events.Write(ctx, tx, events.Event{Subject: events.SubjectVideoRemoved, Payload: map[string]any{"video_id": id}})
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.NotFound("")
	}
	return err
}

// PurgeDeleted has the media worker delete the originals of videos deleted
// more than DeletedRetention ago. It returns how many.
func PurgeDeleted(ctx context.Context, pool *pgxpool.Pool, now time.Time) (int, error) {
	n := 0
	err := db.InTx(ctx, pool, func(tx pgx.Tx) error {
		ids, err := store.New(tx).PurgeDeletedVideos(ctx, now.Add(-DeletedRetention))
		if err != nil {
			return err
		}
		for _, id := range ids {
			if _, err := events.Write(ctx, tx, events.Event{Subject: events.SubjectVideoRemoved, Payload: map[string]any{"video_id": id, "purge": true}}); err != nil {
				return err
			}
		}
		n = len(ids)
		return nil
	})
	return n, err
}

func (s *service) Watchable(ctx context.Context, ids []uuid.UUID) ([]Video, error) {
	p, err := authz.FromContext(ctx)
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	rows, err := s.q.PublishedByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[uuid.UUID]store.ContentVideo, len(rows))
	for _, r := range rows {
		byID[r.ID] = r
	}
	out := make([]Video, 0, len(rows))
	for _, id := range ids {
		v, ok := byID[id]
		if !ok {
			continue
		}
		if v.CreatorID != p.UserID {
			if ok, err := s.mayWatch(ctx, v, p.UserID); err != nil {
				return nil, err
			} else if !ok {
				continue
			}
		}
		out = append(out, toVideo(v))
	}
	return out, nil
}
