package content

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/content/store"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/db"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
)

// MediaSubjects are the media-worker results core-api consumes.
var MediaSubjects = []string{events.SubjectMediaTranscoded, events.SubjectMediaRejected}

// The media folder is videos/<video id>/<media token>; anything else in
// a result is refused.
var mediaPrefix = regexp.MustCompile(`^videos/[0-9a-f-]{36}/[0-9a-f]{32}$`)

// MediaHandler applies media-worker results (ADR 0015): a transcoded video
// passes the moderation gate and is published; a rejected one is marked
// rejected and its creator is told. Both are idempotent: only a video
// still in state uploaded changes.
func MediaHandler(pool *pgxpool.Pool) events.Handler {
	return func(ctx context.Context, _ uuid.UUID, subject string, body []byte) error {
		switch subject {
		case events.SubjectMediaTranscoded:
			var r events.MediaTranscoded
			if err := json.Unmarshal(body, &r); err != nil {
				return nil // malformed: skip
			}
			return applyTranscoded(ctx, pool, r)
		case events.SubjectMediaRejected:
			var r events.MediaRejected
			if err := json.Unmarshal(body, &r); err != nil {
				return nil
			}
			return applyRejected(ctx, pool, r)
		}
		return nil
	}
}

func applyTranscoded(ctx context.Context, pool *pgxpool.Pool, r events.MediaTranscoded) error {
	return db.InTx(ctx, pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		cur, err := q.GetVideoForUpdate(ctx, r.VideoID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		// The prefix must be this video's own folder.
		if cur.State != store.ContentVideoStateUploaded || !mediaPrefix.MatchString(r.Prefix) ||
			r.Prefix != "videos/"+cur.ID.String()+"/"+cur.MediaToken {
			return nil
		}
		// Moderation gate: no automated policy check is defined yet
		// (ADR 0015, OQ-M1), so a clean, readable video is published.
		// User reports and moderator removal still apply afterwards.
		prefix := r.Prefix
		v, err := q.MarkTranscoded(ctx, store.MarkTranscodedParams{
			ID: r.VideoID, PublishedAt: ptr(time.Now().UTC()), MediaPrefix: &prefix,
			DurationMs: pgtype.Int4{Int32: max(r.DurationMS, 0), Valid: true},
			Width:      pgtype.Int4{Int32: r.Width, Valid: r.Width > 0},
			Height:     pgtype.Int4{Int32: r.Height, Valid: r.Height > 0},
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		_, err = events.Write(ctx, tx, publishedEvent(v))
		return err
	})
}

func applyRejected(ctx context.Context, pool *pgxpool.Pool, r events.MediaRejected) error {
	if r.Reason != events.RejectInfected && r.Reason != events.RejectUnreadable && r.Reason != events.RejectTooLong {
		return nil
	}
	return db.InTx(ctx, pool, func(tx pgx.Tx) error {
		reason := r.Reason
		v, err := store.New(tx).MarkRejected(ctx, store.MarkRejectedParams{ID: r.VideoID, Reason: &reason})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		_, err = events.Write(ctx, tx, events.Event{Subject: events.SubjectVideoRejected, Payload: map[string]any{
			"video_id": v.ID, "creator_id": v.CreatorID, "reason": reason,
		}})
		return err
	})
}

func ptr[T any](v T) *T { return &v }
