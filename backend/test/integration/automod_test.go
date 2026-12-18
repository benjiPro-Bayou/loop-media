package integration

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/content"
	"github.com/benjipro-bayou/loop-media/backend/internal/moderation"
	"github.com/benjipro-bayou/loop-media/backend/internal/moderation/rules"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
)

func surgeReport(t *testing.T, video uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(context.Background(),
		`SELECT id FROM moderation.reports WHERE reporter_id = $1 AND target_id = $2 AND reason = $3 AND status = 'open'`,
		rules.SystemReporter, video, moderation.SurgeReason).Scan(&id); err != nil {
		t.Fatalf("surge report for %s: %v", video, err)
	}
	return id
}

// Report surges (ADR 0057): five people, or three with a severe reason,
// take a video out of view until a moderator decides.
func TestReportSurgeHoldsVideo(t *testing.T) {
	creator, viewer := signedUp(t), signedUp(t)
	mod := newUser(t, withRoles(authz.RoleModerator), withMFA(time.Minute))
	video := publishedVideo(t, &creator)
	reportBy := func(n int, reason string, id uuid.UUID) {
		for range n {
			u := signedUp(t)
			if r, _ := report(t, &u, map[string]any{"target_type": "video", "target_id": id, "reason": reason}); r.Status != 201 {
				t.Fatalf("report = %d", r.Status)
			}
		}
	}
	// One person reporting again changes nothing; four people are not enough.
	reportBy(4, "Spam or scams", video)
	time.Sleep(300 * time.Millisecond)
	if s, _ := getVideo(t, &viewer, video); s != 200 {
		t.Fatalf("held after 4 reports: %d", s)
	}
	reportBy(1, "Spam or scams", video)
	eventually(t, "video held", func() bool { s, _ := getVideo(t, &viewer, video); return s == 404 })
	if _, v := getVideo(t, &creator, video); v.State != api.VideoStateInReview {
		t.Fatalf("state = %s", v.State)
	}
	if n := outboxCount(t, "video.held", "video_id", video.String()); n != 1 {
		t.Fatalf("video.held events = %d", n)
	}
	// Cleared: published again, and later reports do not take it down.
	expect(t, do(t, req{method: "POST", path: "/v1/moderation/reports/" + surgeReport(t, video).String() + "/decision", as: &mod, idem: uuid.NewString(),
		body: map[string]any{"status": "no_violation"}}), 200)
	if s, _ := getVideo(t, &viewer, video); s != 200 {
		t.Fatalf("released video: %d", s)
	}
	reportBy(1, "Spam or scams", video)
	time.Sleep(300 * time.Millisecond)
	if s, _ := getVideo(t, &viewer, video); s != 200 {
		t.Fatalf("held again after clearing: %d", s)
	}

	// Severe reasons: three people are enough.
	other := publishedVideo(t, &creator)
	reportBy(3, "Minor safety", other)
	eventually(t, "severe video held", func() bool { s, _ := getVideo(t, &viewer, other); return s == 404 })
}

// Comment spam (ADR 0057): the same text more than three times in ten
// minutes is refused.
func TestCommentSpam(t *testing.T) {
	creator, spammer := signedUp(t), signedUp(t)
	videos := []uuid.UUID{publishedVideo(t, &creator), publishedVideo(t, &creator), publishedVideo(t, &creator), publishedVideo(t, &creator)}
	for i, v := range videos {
		r := do(t, req{method: "POST", path: "/v1/videos/" + v.String() + "/comments", as: &spammer, idem: uuid.NewString(), body: map[string]any{"body": "Follow me for free coins!"}})
		want := 201
		if i == 3 {
			want = 422
		}
		expect(t, r, want)
	}
	expect(t, do(t, req{method: "POST", path: "/v1/videos/" + videos[3].String() + "/comments", as: &spammer, idem: uuid.NewString(), body: map[string]any{"body": "Nice video"}}), 201)
}

// Amharic spelling variants (ADR 0057): a rule term written with one
// homophone letter catches the others.
func TestRulesFoldAmharicVariants(t *testing.T) {
	mod := newUser(t, withRoles(authz.RoleModerator), withMFA(time.Minute))
	creator, fan := signedUp(t), signedUp(t)
	video := publishedVideo(t, &creator)
	code := "KW-AM" + strings.ToUpper(strings.ReplaceAll(uuid.NewString()[:8], "-", ""))
	word := "ሐሰተኛ" + uuid.NewString()[:4]
	r := do(t, req{method: "POST", path: "/v1/moderation/keyword-lists", as: &mod, idem: uuid.NewString(),
		body: map[string]any{"code": code, "name": "Amharic test", "terms": []string{word}}})
	expect(t, r, 201)
	var list api.KeywordList
	r.json(t, &list)
	createRule(t, &mod, map[string]any{"name": "Amharic block", "enabled": true, "kind": "keyword", "list_id": list.Id,
		"surfaces": []string{"comment"}, "action": "block"})
	variant := "ሀሠተኛ" + word[len("ሐሰተኛ"):]
	expect(t, do(t, req{method: "POST", path: "/v1/videos/" + video.String() + "/comments", as: &fan, idem: uuid.NewString(), body: map[string]any{"body": "እሱ " + variant + " ነው"}}), 422)
}

// Visual classifier (ADR 0057): a high score holds the video for review,
// a middling one publishes it with a report.
func TestClassifierScores(t *testing.T) {
	creator, viewer := signedUp(t), signedUp(t)
	result := func(labels map[string]float64) uuid.UUID {
		id, token := uploadedVideo(t, &creator)
		mediaResult(t, events.SubjectMediaTranscoded, id, events.MediaTranscoded{VideoID: id, Prefix: "videos/" + id.String() + "/" + token, DurationMS: 3000, Labels: labels})
		eventually(t, "transcoded", func() bool {
			_, v := getVideo(t, &creator, id)
			return v.State == api.VideoStateInReview || v.State == api.VideoStatePublished
		})
		return id
	}
	reason := func(id uuid.UUID) string {
		var r string
		_ = pool.QueryRow(context.Background(), `SELECT reason FROM moderation.reports WHERE reporter_id = $1 AND target_id = $2 AND status = 'open'`,
			rules.SystemReporter, id).Scan(&r)
		return r
	}
	held := result(map[string]float64{"nudity": 0.95, "violence": 0.1})
	if s, _ := getVideo(t, &viewer, held); s != 404 || reason(held) != content.AutoHoldReason {
		t.Fatalf("high score: viewer %d, report %q", s, reason(held))
	}
	if n := outboxCount(t, "video.published", "video_id", held.String()); n != 0 {
		t.Fatalf("held video published %d times", n)
	}
	queued := result(map[string]float64{"violence": 0.7})
	if s, _ := getVideo(t, &viewer, queued); s != 200 || reason(queued) != content.AutoReviewReason {
		t.Fatalf("middling score: viewer %d, report %q", s, reason(queued))
	}
	clean := result(map[string]float64{"nudity": 0.1})
	if s, _ := getVideo(t, &viewer, clean); s != 200 || reason(clean) != "" {
		t.Fatalf("low score: viewer %d, report %q", s, reason(clean))
	}
}
