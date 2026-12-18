package moderation

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/audit"
	"github.com/benjipro-bayou/loop-media/backend/internal/content"
	"github.com/benjipro-bayou/loop-media/backend/internal/moderation/rules"
	"github.com/benjipro-bayou/loop-media/backend/internal/moderation/store"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/db"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
)

// Report surges (ADR 0057). When many different people report one video
// within an hour, it is taken out of view until a moderator looks: a
// moderator releases it (it is published again) or removes it. One person
// cannot do it alone, since a reporter has one open report per target.

// Surge thresholds.
const (
	SurgeWindow    = time.Hour
	SurgeReporters = 5 // distinct reporters, any reason
	SurgeSevere    = 3 // distinct reporters with a severe reason
	// SurgeReason is the report reason moderators see in the queue.
	SurgeReason = "Automated hold: many reports"
)

// SevereReasons are report reasons where waiting for a moderator could
// cause harm, so fewer reports hold the video.
var SevereReasons = []string{"Minor safety", "Self-harm or suicide", "Violence or dangerous acts", "Nudity or sexual content"}

// SurgeSubjects are the events SurgeHandler consumes.
var SurgeSubjects = []string{events.SubjectReportCreated}

// SurgeHandler holds a video when reports about it surge. Replays change
// nothing: only a published video is held.
func SurgeHandler(pool *pgxpool.Pool) events.Handler {
	return func(ctx context.Context, _ uuid.UUID, _ string, body []byte) error {
		var e struct {
			TargetType string    `json:"target_type"`
			TargetID   uuid.UUID `json:"target_id"`
		}
		if err := json.Unmarshal(body, &e); err != nil || e.TargetType != TargetVideo || e.TargetID == uuid.Nil {
			return nil
		}
		n, err := store.New(pool).RecentReporters(ctx, store.RecentReportersParams{TargetType: TargetVideo, TargetID: e.TargetID,
			Severe: SevereReasons, SystemReporter: rules.SystemReporter, SinceAt: time.Now().Add(-SurgeWindow)})
		if err != nil {
			return err
		}
		if n.Reporters < SurgeReporters && n.Severe < SurgeSevere {
			return nil
		}
		// Once a moderator has cleared a surge hold, reports go to the
		// queue without taking the video down again.
		cleared, err := store.New(pool).SystemReportCleared(ctx, store.SystemReportClearedParams{SystemReporter: rules.SystemReporter,
			TargetType: TargetVideo, TargetID: e.TargetID, Reason: SurgeReason})
		if err != nil || cleared {
			return err
		}
		return db.InTx(ctx, pool, func(tx pgx.Tx) error {
			v, held, err := content.HoldPublished(ctx, tx, e.TargetID)
			if err != nil || !held {
				return err
			}
			details := fmt.Sprintf("%d people reported it within an hour (%d with a severe reason)", n.Reporters, n.Severe)
			if _, err := rules.FileReview(ctx, tx, rules.Target{Type: TargetVideo, ID: v.ID}, SurgeReason, "Report surge", details); err != nil {
				return err
			}
			return audit.Record(ctx, tx, audit.Entry{ActorID: uuid.Nil, Action: "video.auto_held", SubjectType: "video", SubjectID: v.ID,
				Details: map[string]any{"reporters": n.Reporters, "severe": n.Severe, "creator_id": v.CreatorID}})
		})
	}
}
