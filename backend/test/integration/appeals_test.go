package integration

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
)

func appeal(t *testing.T, as *user, body map[string]any) response {
	t.Helper()
	return do(t, req{method: "POST", path: "/v1/appeals", as: as, idem: uuid.NewString(), body: body})
}

func decide(t *testing.T, as *user, id uuid.UUID, outcome, note string) response {
	t.Helper()
	return do(t, req{method: "POST", path: "/v1/moderation/appeals/" + id.String() + "/decision", as: as, idem: uuid.NewString(),
		body: map[string]any{"outcome": outcome, "note": note}})
}

func TestVideoAppealOverturned(t *testing.T) {
	first := newUser(t, withRoles(authz.RoleModerator), withMFA(time.Minute))
	second := newUser(t, withRoles(authz.RoleModerator), withMFA(time.Minute))
	creator, other := signedUp(t), signedUp(t)
	tk := startUpload(t, &creator, 1000)
	publish(t, tk.VideoId, time.Now())
	if _, err := pool.Exec(context.Background(), `UPDATE content.videos SET media_prefix = 'videos/x' WHERE id = $1`, tk.VideoId); err != nil {
		t.Fatal(err)
	}

	// Nothing to appeal before a removal; someone else's video never.
	expect(t, appeal(t, &creator, map[string]any{"target_type": "video", "video_id": tk.VideoId, "statement": "why?"}), 422)
	expect(t, appeal(t, &creator, map[string]any{"target_type": "account", "statement": "why?"}), 422)
	expect(t, appeal(t, &creator, map[string]any{"target_type": "video", "statement": "why?"}), 422)

	expect(t, do(t, req{method: "PUT", path: "/v1/admin/videos/" + tk.VideoId.String() + "/removal", as: &first, body: map[string]any{"reason": "Violence or dangerous acts"}}), 200)
	expect(t, appeal(t, &other, map[string]any{"target_type": "video", "video_id": tk.VideoId, "statement": "not mine"}), 422)

	// The creator sees the removal and hears about it.
	st := liveCall[api.AccountStatus](t, req{method: "GET", path: "/v1/account/status", as: &creator}, 200)
	if len(st.RemovedVideos) != 1 || st.RemovedVideos[0].VideoId != tk.VideoId || st.RemovedVideos[0].Reason != "Violence or dangerous acts" || st.RemovedVideos[0].Caption != "hello" {
		t.Fatalf("status = %+v", st)
	}
	eventually(t, "video_removed notification", func() bool {
		for _, n := range notificationsOf(t, &creator).Items {
			if n.Kind == "video_removed" && n.VideoId != nil && *n.VideoId == tk.VideoId {
				return true
			}
		}
		return false
	})

	r := appeal(t, &creator, map[string]any{"target_type": "video", "video_id": tk.VideoId, "statement": "Harness and mat are in the first 3 seconds."})
	expect(t, r, 201)
	var a api.Appeal
	r.json(t, &a)
	if a.Status != "pending" || a.OriginalAction != "removed" || a.OriginalReason != "Violence or dangerous acts" {
		t.Fatalf("appeal = %+v", a)
	}
	again := appeal(t, &creator, map[string]any{"target_type": "video", "video_id": tk.VideoId, "statement": "again"})
	expect(t, again, 200)

	// Queue and detail.
	q := liveCall[api.AppealPage](t, req{method: "GET", path: "/v1/moderation/appeals?limit=100", as: &second}, 200)
	found := false
	for _, it := range q.Items {
		found = found || it.Id == a.Id
	}
	if !found {
		t.Fatal("appeal not in the pending queue")
	}
	d := liveCall[api.AppealDetail](t, req{method: "GET", path: "/v1/moderation/appeals/" + a.Id.String(), as: &second}, 200)
	if d.Appeal.Id != a.Id || d.PreviousAppeals != 0 {
		t.Fatalf("detail = %+v", d)
	}

	// The moderator who removed it cannot decide; a note is required.
	expect(t, decide(t, &first, a.Id, "overturn", "mine"), 422)
	expect(t, decide(t, &second, a.Id, "overturn", ""), 400)
	expect(t, decide(t, &second, a.Id, "escalate", "Needs policy input"), 200)
	expect(t, decide(t, &second, a.Id, "escalate", "Needs policy input"), 200) // repeat is harmless
	r = decide(t, &second, a.Id, "overturn", "Safety equipment visible")
	expect(t, r, 200)
	r.json(t, &a)
	if a.Status != "overturned" || a.DecidedAt == nil {
		t.Fatalf("decided = %+v", a)
	}
	expect(t, decide(t, &second, a.Id, "uphold", "changed my mind"), 409)
	expect(t, do(t, req{method: "GET", path: "/v1/videos/" + tk.VideoId.String(), as: &other}), 200) // restored
	st = liveCall[api.AccountStatus](t, req{method: "GET", path: "/v1/account/status", as: &creator}, 200)
	if len(st.RemovedVideos) != 0 || len(st.Appeals) != 1 || st.Appeals[0].Status != "overturned" {
		t.Fatalf("status after = %+v", st)
	}
	eventually(t, "appeal_decided notification", func() bool {
		for _, n := range notificationsOf(t, &creator).Items {
			if n.Kind == "appeal_decided" && n.AppealId != nil && *n.AppealId == a.Id && n.Status == "overturned" {
				return true
			}
		}
		return false
	})
	mine := liveCall[api.AppealPage](t, req{method: "GET", path: "/v1/moderation/appeals?mine=true", as: &second}, 200)
	if len(mine.Items) == 0 || mine.Items[0].Id != a.Id {
		t.Fatalf("mine = %+v", mine)
	}
	stats := liveCall[api.AppealStats](t, req{method: "GET", path: "/v1/moderation/appeals/stats", as: &second}, 200)
	if stats.Overturned30d < 1 || stats.MedianMinutesToDecision30d == nil {
		t.Fatalf("stats = %+v", stats)
	}
}

func TestAccountAppealWhileSuspended(t *testing.T) {
	first := newUser(t, withRoles(authz.RoleModerator), withMFA(time.Minute))
	second := newUser(t, withRoles(authz.RoleModerator), withMFA(time.Minute))
	creator := signedUp(t)
	expect(t, act(t, &first, creator.ID, map[string]any{"action": "suspend", "reason": "Spam or scams", "days": 7}), 200)
	eventually(t, "account_action notification", func() bool {
		var n int64
		_ = pool.QueryRow(context.Background(), `SELECT count(*) FROM notifications.notifications WHERE user_id = $1 AND kind = 'account_action' AND status = 'suspend'`, creator.ID).Scan(&n)
		return n == 1
	})

	// Suspended: status and appeals still work, the rest does not.
	expect(t, do(t, req{method: "GET", path: "/v1/feed", as: &creator}), 403)
	st := liveCall[api.AccountStatus](t, req{method: "GET", path: "/v1/account/status", as: &creator}, 200)
	if st.Standing == nil || st.Standing.Status != "suspended" {
		t.Fatalf("status = %+v", st)
	}
	r := appeal(t, &creator, map[string]any{"target_type": "account", "statement": "I sent one link to a friend."})
	expect(t, r, 201)
	var a api.Appeal
	r.json(t, &a)
	if a.OriginalAction != "suspended" || a.TargetId != creator.ID {
		t.Fatalf("appeal = %+v", a)
	}

	// Upheld: still suspended, and the same decision can't be appealed again.
	expect(t, decide(t, &second, a.Id, "uphold", "Mass DMs confirmed"), 200)
	expect(t, do(t, req{method: "GET", path: "/v1/feed", as: &creator}), 403)
	expect(t, appeal(t, &creator, map[string]any{"target_type": "account", "statement": "Please look again."}), 422)

	// A new action is a new decision, so it can be appealed.
	expect(t, act(t, &first, creator.ID, map[string]any{"action": "suspend", "reason": "Spam or scams", "days": 14}), 200)
	r = appeal(t, &creator, map[string]any{"target_type": "account", "statement": "Please look again."})
	expect(t, r, 201)
	r.json(t, &a)
	d := liveCall[api.AppealDetail](t, req{method: "GET", path: "/v1/moderation/appeals/" + a.Id.String(), as: &second}, 200)
	if d.PreviousAppeals != 1 || d.Standing == nil {
		t.Fatalf("detail = %+v", d)
	}
	expect(t, decide(t, &second, a.Id, "overturn", "First offence"), 200)
	expect(t, do(t, req{method: "GET", path: "/v1/feed", as: &creator}), 200)
	if rows := auditFor(t, "appeal", a.Id); len(rows) != 1 {
		t.Fatalf("audit rows = %d", len(rows))
	}
}
