package integration

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
)

func act(t *testing.T, as *user, target uuid.UUID, body map[string]any) response {
	t.Helper()
	return do(t, req{method: "POST", path: "/v1/admin/users/" + target.String() + "/actions", as: as, idem: uuid.NewString(), body: body})
}

func TestAccountEnforcement(t *testing.T) {
	mod := newUser(t, withRoles(authz.RoleModerator), withMFA(time.Minute))
	staleMod := newUser(t, withRoles(authz.RoleModerator))
	name := "enforce" + word()
	target := signedUp(t, withName(name))
	friend := signedUp(t)
	video := publishedVideo(t, &target)

	// Directory: search by handle and by ID; step-up MFA is required.
	expect(t, do(t, req{method: "GET", path: "/v1/admin/users?q=" + name, as: &staleMod}), 403)
	for _, q := range []string{target.ID.String(), strings.ToUpper(name)} {
		page := liveCall[api.AdminUserPage](t, req{method: "GET", path: "/v1/admin/users?q=" + q, as: &mod}, 200)
		if len(page.Items) != 1 || page.Items[0].User.Id != target.ID || page.Items[0].Standing != nil {
			t.Fatalf("search %q = %+v", q, page)
		}
	}
	page := liveCall[api.AdminUserPage](t, req{method: "GET", path: "/v1/admin/users?q=%25", as: &mod}, 200) // LIKE wildcards are literal
	for _, it := range page.Items {
		if !strings.Contains(it.User.Handle+it.User.DisplayName, "%") {
			t.Fatalf("q=%% matched %q", it.User.Handle)
		}
	}

	// Validation and own-account refusal.
	expect(t, act(t, &mod, target.ID, map[string]any{"action": "ban", "reason": "Spam", "days": 3}), 400)
	expect(t, act(t, &mod, target.ID, map[string]any{"action": "suspend", "reason": ""}), 400)
	expect(t, act(t, &mod, mod.ID, map[string]any{"action": "strike", "reason": "Spam"}), 422)
	expect(t, act(t, &mod, uuid.New(), map[string]any{"action": "strike", "reason": "Spam"}), 404)

	// Restrict: no posting, reading still works.
	r := act(t, &mod, target.ID, map[string]any{"action": "restrict", "reason": "Spam", "note": "scam links", "days": 7})
	expect(t, r, 200)
	var d api.AdminUserDetail
	r.json(t, &d)
	if d.Standing == nil || d.Standing.Status != "restricted" || d.Standing.Until == nil || d.VideosPublished != 1 || len(d.Actions) != 1 {
		t.Fatalf("after restrict = %+v", d)
	}
	cr := do(t, req{method: "POST", path: "/v1/videos/" + video.String() + "/comments", as: &target, idem: uuid.NewString(), body: map[string]any{"body": "hi"}})
	expect(t, cr, 403)
	if p := cr.problem(t); !strings.HasSuffix(p.Type, "/account-standing") || p.Title != "Account restricted" {
		t.Fatalf("problem = %+v", p)
	}
	expect(t, do(t, req{method: "POST", path: "/v1/videos/uploads", as: &target, idem: uuid.NewString(), body: map[string]any{"content_type": "video/mp4", "size_bytes": 1000}}), 403)
	expect(t, do(t, req{method: "GET", path: "/v1/feed", as: &target}), 200)

	// Suspend: refused everywhere except the account and support.
	expect(t, act(t, &mod, target.ID, map[string]any{"action": "suspend", "reason": "Spam", "days": 3}), 200)
	sr := do(t, req{method: "GET", path: "/v1/feed", as: &target})
	expect(t, sr, 403)
	if p := sr.problem(t); p.Title != "Account suspended" {
		t.Fatalf("problem = %+v", p)
	}
	expect(t, do(t, req{method: "GET", path: "/v1/users/me", as: &target}), 200)
	expect(t, do(t, req{method: "GET", path: "/v1/support/tickets", as: &target}), 200)
	expect(t, do(t, req{method: "GET", path: "/v1/feed", as: &friend}), 200)

	counts := liveCall[api.StandingCounts](t, req{method: "GET", path: "/v1/admin/users/standing-counts", as: &mod}, 200)
	if counts.Suspended < 1 {
		t.Fatalf("counts = %+v", counts)
	}
	suspended := liveCall[api.AdminUserPage](t, req{method: "GET", path: "/v1/admin/users?standing=suspended&limit=100", as: &mod}, 200)
	found := false
	for _, it := range suspended.Items {
		found = found || it.User.Id == target.ID
	}
	if !found {
		t.Fatal("suspended account not in the suspended filter")
	}

	// An expired suspension no longer applies.
	if _, err := pool.Exec(context.Background(), `UPDATE moderation.account_standing SET until = now() - interval '1 second' WHERE user_id = $1`, target.ID); err != nil {
		t.Fatal(err)
	}
	expect(t, do(t, req{method: "GET", path: "/v1/feed", as: &target}), 200)

	// Ban, strike, reinstate; every action is audited.
	expect(t, act(t, &mod, target.ID, map[string]any{"action": "ban", "reason": "Fraud"}), 200)
	expect(t, do(t, req{method: "GET", path: "/v1/feed", as: &target}), 403)
	expect(t, act(t, &mod, target.ID, map[string]any{"action": "strike", "reason": "Fraud"}), 200)
	r = act(t, &mod, target.ID, map[string]any{"action": "reinstate", "reason": "Appeal upheld"})
	expect(t, r, 200)
	d = api.AdminUserDetail{}
	r.json(t, &d)
	if d.Standing != nil || d.Strikes != 1 || len(d.Actions) != 5 || d.Actions[0].Action != "reinstate" {
		t.Fatalf("after reinstate = %+v", d)
	}
	expect(t, do(t, req{method: "POST", path: "/v1/videos/" + video.String() + "/comments", as: &target, idem: uuid.NewString(), body: map[string]any{"body": "back"}}), 201)
	if rows := auditFor(t, "user", target.ID); len(rows) != 5 {
		t.Fatalf("audit rows = %d, want 5", len(rows))
	}
	got := liveCall[api.AdminUserDetail](t, req{method: "GET", path: "/v1/admin/users/" + target.ID.String(), as: &mod}, 200)
	if got.User.Id != target.ID || got.Strikes != 1 {
		t.Fatalf("detail = %+v", got)
	}
}

func TestAdminContentList(t *testing.T) {
	mod := newUser(t, withRoles(authz.RoleModerator), withMFA(time.Minute))
	creator := signedUp(t)
	viewer := signedUp(t)
	tag := "admincontent" + word()
	tk := startUpload(t, &creator, 1000)
	publish(t, tk.VideoId, time.Now())
	if _, err := pool.Exec(context.Background(), `UPDATE content.videos SET caption = $2, media_prefix = 'videos/x' WHERE id = $1`, tk.VideoId, "clip "+tag); err != nil {
		t.Fatal(err)
	}
	expect(t, do(t, req{method: "POST", path: "/v1/videos/" + tk.VideoId.String() + "/views", as: &viewer, body: map[string]any{"source": "feed", "watched_ms": 2000}}), 204)
	_, _ = report(t, &viewer, map[string]any{"target_type": "video", "target_id": tk.VideoId, "reason": "Spam"})

	page := liveCall[api.AdminVideoPage](t, req{method: "GET", path: "/v1/admin/videos?q=" + tag, as: &mod}, 200)
	if len(page.Items) != 1 || page.Items[0].Video.Id != tk.VideoId || page.Items[0].Views != 1 || page.Items[0].Reports != 1 || page.Items[0].CreatorHandle == "" {
		t.Fatalf("content list = %+v", page)
	}
	byCreator := liveCall[api.AdminVideoPage](t, req{method: "GET", path: "/v1/admin/videos?state=published&creator_id=" + creator.ID.String(), as: &mod}, 200)
	if len(byCreator.Items) != 1 {
		t.Fatalf("by creator = %+v", byCreator)
	}

	removal := "/v1/admin/videos/" + tk.VideoId.String() + "/removal"
	expect(t, do(t, req{method: "PUT", path: removal, as: &mod, body: map[string]any{"reason": ""}}), 400)
	v := liveCall[api.Video](t, req{method: "PUT", path: removal, as: &mod, body: map[string]any{"reason": "Dangerous acts"}}, 200)
	if v.State != "removed" {
		t.Fatalf("state = %s", v.State)
	}
	expect(t, do(t, req{method: "GET", path: "/v1/videos/" + tk.VideoId.String(), as: &viewer}), 404)
	expect(t, do(t, req{method: "PUT", path: removal, as: &mod, body: map[string]any{"reason": "Dangerous acts"}}), 200) // repeat is harmless

	restore := "/v1/admin/videos/" + tk.VideoId.String() + "/restoration"
	v = liveCall[api.Video](t, req{method: "POST", path: restore, as: &mod, body: map[string]any{"reason": "Appeal upheld"}}, 200)
	if v.State != "published" {
		t.Fatalf("state = %s", v.State)
	}
	expect(t, do(t, req{method: "GET", path: "/v1/videos/" + tk.VideoId.String(), as: &viewer}), 200)
	// media-worker puts the served files back.
	if n := outboxCount(t, "video.restored", "video_id", tk.VideoId.String()); n != 1 {
		t.Fatalf("video.restored events = %d, want 1", n)
	}
	if rows := auditFor(t, "video", tk.VideoId); len(rows) != 3 {
		t.Fatalf("audit rows = %d, want 3", len(rows))
	}

	// A video that never finished processing cannot be restored.
	raw := startUpload(t, &creator, 1000)
	publish(t, raw.VideoId, time.Now())
	expect(t, do(t, req{method: "PUT", path: "/v1/admin/videos/" + raw.VideoId.String() + "/removal", as: &mod, body: map[string]any{"reason": "Spam"}}), 200)
	expect(t, do(t, req{method: "POST", path: "/v1/admin/videos/" + raw.VideoId.String() + "/restoration", as: &mod, body: map[string]any{"reason": "Spam"}}), 409)
}
