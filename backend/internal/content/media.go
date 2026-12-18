package content

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/content/store"
	"github.com/benjipro-bayou/loop-media/backend/internal/moderation/rules"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/db"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
	"github.com/benjipro-bayou/loop-media/backend/internal/safety"
)

// MediaSubjects are the media-worker results core-api consumes.
var MediaSubjects = []string{events.SubjectMediaTranscoded, events.SubjectMediaRejected}

// The media folder is videos/<video id>/<media token>; anything else in
// a result is refused.
var mediaPrefix = regexp.MustCompile(`^videos/[0-9a-f-]{36}/[0-9a-f]{32}$`)

// Hold is the new-account hold (ADR 0015, OQ-M1 default): the first
// First videos of an account younger than MaxAge wait in in_review, with a
// system report in the moderation queue, until a moderator releases them.
type Hold struct {
	MaxAge time.Duration
	First  int64
	// AccountCreated returns when the creator's account was made; an
	// error of pgx.ErrNoRows counts as a brand-new account.
	AccountCreated func(ctx context.Context, creator uuid.UUID) (time.Time, error)
}

// Hold defaults: the first 3 videos of accounts under 24 hours old.
const (
	DefaultHoldAge   = 24 * time.Hour
	DefaultHoldFirst = 3
	// HoldReason is the report reason moderators see in the queue.
	HoldReason = "New account review"
	// AutoHoldReason and AutoReviewReason are the queue reasons of the
	// visual classifier (ADR 0057).
	AutoHoldReason   = "Automated hold: visual classifier"
	AutoReviewReason = "Automated review: visual classifier"
)

// MediaHandler applies media-worker results (ADR 0015): a transcoded video
// passes the moderation gate and is published (or held for review, see
// Hold; nil means no hold); a rejected one is marked rejected and its
// creator is told. Both are idempotent: only a video still in state
// uploaded changes.
//
// handles names creators in the titles of their original sounds (ADR
// 0041); nil titles them "original sound".
func MediaHandler(pool *pgxpool.Pool, hold *Hold, handles func(ctx context.Context, user uuid.UUID) (string, error)) events.Handler {
	return func(ctx context.Context, _ uuid.UUID, subject string, body []byte) error {
		switch subject {
		case events.SubjectMediaTranscoded:
			var r events.MediaTranscoded
			if err := json.Unmarshal(body, &r); err != nil {
				return nil // malformed: skip
			}
			return applyTranscoded(ctx, pool, hold, handles, r)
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

func applyTranscoded(ctx context.Context, pool *pgxpool.Pool, hold *Hold, handles func(context.Context, uuid.UUID) (string, error), r events.MediaTranscoded) error {
	title := "original sound"
	if handles != nil && r.AudioKey != "" {
		// Looked up before the transaction; a missing profile keeps the
		// plain title.
		if cur, err := store.New(pool).GetVideo(ctx, r.VideoID); err == nil {
			if h, err := handles(ctx, cur.CreatorID); err == nil && h != "" {
				title = "original sound - @" + h
			}
		}
	}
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
		// Moderation gate: the virus scan and caption rules have run; a
		// new account's first videos wait for a moderator (Hold). User
		// reports and moderator removal still apply afterwards.
		held, err := hold.applies(ctx, q, cur)
		if err != nil {
			return err
		}
		// Visual classifier (ADR 0057): a high score holds the video, a
		// middling one publishes it with a report for moderators.
		action, label, score := safety.Verdict(r.Labels)
		if action == "hold" {
			held = true
		}
		state, publishedAt := store.ContentVideoStatePublished, ptr(time.Now().UTC())
		switch {
		case held:
			state, publishedAt = store.ContentVideoStateInReview, nil
		case cur.PublishAt != nil && cur.PublishAt.After(*publishedAt):
			// Scheduled post (ADR 0045): PublishDue publishes it.
			state, publishedAt = store.ContentVideoStateScheduled, nil
		}
		prefix := r.Prefix
		v, err := q.MarkTranscoded(ctx, store.MarkTranscodedParams{
			NewState: state, ID: r.VideoID, PublishedAt: publishedAt, MediaPrefix: &prefix,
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
		// The extracted audio becomes the creator's original sound; a
		// video recorded over a picked sound keeps that sound.
		if r.AudioKey == prefix+"/audio.m4a" && !cur.SoundID.Valid {
			if err := q.InsertSound(ctx, store.InsertSoundParams{ID: uuid.New(), OwnerID: v.CreatorID, SourceVideoID: v.ID,
				Title: title, DurationMs: max(r.DurationMS, 0), AudioKey: r.AudioKey}); err != nil {
				return err
			}
			if err := q.SetOwnSound(ctx, v.ID); err != nil {
				return err
			}
		}
		if action != "" {
			reason := AutoReviewReason
			if action == "hold" {
				reason = AutoHoldReason
			}
			if _, err := rules.FileReview(ctx, tx, rules.Target{Type: "video", ID: v.ID}, reason, "Possible "+label,
				fmt.Sprintf("Visual classifier: %s %.2f", label, score)); err != nil {
				return err
			}
		}
		if held && action != "hold" {
			_, err = rules.FileReview(ctx, tx, rules.Target{Type: "video", ID: v.ID}, HoldReason, "First videos",
				"Held before publishing: one of the first videos of an account under a day old.")
			return err
		}
		if held || state == store.ContentVideoStateScheduled {
			return nil
		}
		_, err = events.Write(ctx, tx, publishedEvent(v))
		return err
	})
}

// applies says whether the hold covers this video.
func (h *Hold) applies(ctx context.Context, q *store.Queries, v store.ContentVideo) (bool, error) {
	if h == nil || h.AccountCreated == nil || h.MaxAge <= 0 || h.First <= 0 {
		return false, nil
	}
	created, err := h.AccountCreated(ctx, v.CreatorID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		// No profile yet: treat as brand new.
	case err != nil:
		return false, err
	case time.Since(created) >= h.MaxAge:
		return false, nil
	}
	n, err := q.CountTranscodedByCreator(ctx, store.CountTranscodedByCreatorParams{CreatorID: v.CreatorID, ID: v.ID})
	if err != nil {
		return false, err
	}
	return n < h.First, nil
}

func applyRejected(ctx context.Context, pool *pgxpool.Pool, r events.MediaRejected) error {
	if r.Reason != events.RejectInfected && r.Reason != events.RejectUnreadable && r.Reason != events.RejectTooLong && r.Reason != events.RejectBlocked {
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
		if _, err := events.Write(ctx, tx, events.Event{Subject: events.SubjectVideoRejected, Payload: map[string]any{
			"video_id": v.ID, "creator_id": v.CreatorID, "reason": reason,
		}}); err != nil {
			return err
		}
		if r.Reason != events.RejectBlocked || r.Match == nil {
			return nil
		}
		// A hash-list hit goes to moderation for a hotline report (ADR 0054).
		_, err = events.Write(ctx, tx, events.Event{Subject: events.SubjectSafetyMatched, Payload: SafetyMatched{
			VideoID: v.ID, CreatorID: v.CreatorID, SafetyMatch: *r.Match,
		}})
		return err
	})
}

// SafetyMatched is the safety.matched payload (ADR 0054).
type SafetyMatched struct {
	VideoID   uuid.UUID `json:"video_id"`
	CreatorID uuid.UUID `json:"creator_id"`
	events.SafetyMatch
}

func ptr[T any](v T) *T { return &v }
