package integration

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/content"
	"github.com/benjipro-bayou/loop-media/backend/internal/moderation/rules"
	"github.com/benjipro-bayou/loop-media/backend/internal/notifications"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
)

// newAccounts are the creators the harness treats as under a day old; every
// other test user counts as an old account, so the hold leaves them alone.
var newAccounts sync.Map

var testHold = &content.Hold{MaxAge: content.DefaultHoldAge, First: content.DefaultHoldFirst,
	AccountCreated: func(_ context.Context, id uuid.UUID) (time.Time, error) {
		if _, ok := newAccounts.Load(id); ok {
			return time.Now().Add(-time.Hour), nil
		}
		return time.Time{}, nil
	}}

func transcode(t *testing.T, creator *user) uuid.UUID {
	t.Helper()
	id, token := uploadedVideo(t, creator)
	mediaResult(t, events.SubjectMediaTranscoded, id, events.MediaTranscoded{VideoID: id, Prefix: "videos/" + id.String() + "/" + token, DurationMS: 3000})
	eventually(t, "video transcoded", func() bool {
		_, v := getVideo(t, creator, id)
		return v.State == api.VideoStateInReview || v.State == api.VideoStatePublished
	})
	return id
}

func holdReport(t *testing.T, video uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(context.Background(),
		`SELECT id FROM moderation.reports WHERE reporter_id = $1 AND target_type = 'video' AND target_id = $2 AND reason = $3 AND status = 'open'`,
		rules.SystemReporter, video, content.HoldReason).Scan(&id); err != nil {
		t.Fatalf("hold report for %s: %v", video, err)
	}
	return id
}

func TestNewAccountHold(t *testing.T) {
	creator, viewer := signedUp(t), signedUp(t)
	mod := newUser(t, withRoles("moderator"), withMFA(time.Minute))
	newAccounts.Store(creator.ID, true)
	t.Cleanup(func() { newAccounts.Delete(creator.ID) })

	// The first 3 videos wait for review; the 4th is published.
	var held []uuid.UUID
	for range 3 {
		held = append(held, transcode(t, &creator))
	}
	fourth := transcode(t, &creator)
	if _, v := getVideo(t, &creator, fourth); v.State != api.VideoStatePublished {
		t.Fatalf("4th video state = %s", v.State)
	}
	for _, id := range held {
		_, v := getVideo(t, &creator, id)
		if v.State != api.VideoStateInReview || v.Playback == nil || v.PublishedAt != nil {
			t.Fatalf("held video = %+v", v)
		}
		if s, _ := getVideo(t, &viewer, id); s != 404 {
			t.Fatalf("viewer sees a held video: %d", s)
		}
		if s, v := getVideo(t, &mod, id); s != 200 || v.Playback == nil {
			t.Fatalf("moderator gets %d for a held video", s)
		}
		if n := outboxCount(t, "video.published", "video_id", id.String()); n != 0 {
			t.Fatalf("held video emitted video.published %d times", n)
		}
	}

	// No violation publishes the video; action taken removes it.
	expect(t, do(t, req{method: "POST", path: "/v1/moderation/reports/" + holdReport(t, held[0]).String() + "/decision", as: &mod, idem: uuid.NewString(),
		body: map[string]any{"status": "no_violation"}}), 200)
	if s, v := getVideo(t, &viewer, held[0]); s != 200 || v.State != api.VideoStatePublished || v.PublishedAt == nil {
		t.Fatalf("released video: %d %+v", s, v)
	}
	if n := outboxCount(t, "video.published", "video_id", held[0].String()); n != 1 {
		t.Fatalf("released video emitted video.published %d times", n)
	}
	expect(t, do(t, req{method: "POST", path: "/v1/moderation/reports/" + holdReport(t, held[1]).String() + "/decision", as: &mod, idem: uuid.NewString(),
		body: map[string]any{"status": "action_taken"}}), 200)
	if _, v := getVideo(t, &creator, held[1]); v.State != api.VideoStateRemoved {
		t.Fatalf("held video after action taken = %s", v.State)
	}

	// An older account is never held.
	newAccounts.Delete(creator.ID)
	other := signedUp(t)
	if _, v := getVideo(t, &other, transcode(t, &other)); v.State != api.VideoStatePublished {
		t.Fatalf("old account's video state = %s", v.State)
	}
}

func TestNotificationRetention(t *testing.T) {
	u := signedUp(t)
	ctx := context.Background()
	old, fresh := uuid.New(), uuid.New()
	for _, n := range []struct {
		id  uuid.UUID
		age time.Duration
	}{{old, notifications.Retention + time.Hour}, {fresh, notifications.Retention - time.Hour}} {
		if _, err := pool.Exec(ctx, `INSERT INTO notifications.notifications (id, user_id, kind, actor_id, created_at) VALUES ($1, $2, 'follow', $2, $3)`,
			n.id, u.ID, time.Now().Add(-n.age)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := notifications.Purge(ctx, pool, time.Now()); err != nil {
		t.Fatal(err)
	}
	var left []uuid.UUID
	rows, err := pool.Query(ctx, `SELECT id FROM notifications.notifications WHERE user_id = $1`, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id uuid.UUID
		_ = rows.Scan(&id)
		left = append(left, id)
	}
	if len(left) != 1 || left[0] != fresh {
		t.Fatalf("after purge: %v, want only %s", left, fresh)
	}
}
