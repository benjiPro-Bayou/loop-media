package integration

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
)

// signedUp creates a user's profile the way the apps do, by asking for /me.
func signedUp(t *testing.T, opts ...userOpt) user {
	t.Helper()
	u := newUser(t, opts...)
	expect(t, do(t, req{method: "GET", path: "/v1/users/me", as: &u}), 200)
	return u
}

func publishedVideo(t *testing.T, creator *user) uuid.UUID {
	t.Helper()
	tk := startUpload(t, creator, 1000)
	publish(t, tk.VideoId, time.Now())
	return tk.VideoId
}

func profile(t *testing.T, as *user, id uuid.UUID) api.UserProfile {
	t.Helper()
	r := do(t, req{method: "GET", path: "/v1/users/" + id.String(), as: as})
	expect(t, r, 200)
	var p api.UserProfile
	r.json(t, &p)
	return p
}

func videoStats(t *testing.T, as *user, id uuid.UUID) api.VideoStats {
	t.Helper()
	r := do(t, req{method: "GET", path: "/v1/videos/" + id.String() + "/stats", as: as})
	expect(t, r, 200)
	var s api.VideoStats
	r.json(t, &s)
	return s
}

func TestFollowAndProfileCounts(t *testing.T) {
	alice, bob := signedUp(t), signedUp(t)
	path := "/v1/users/" + bob.ID.String() + "/follow"
	expect(t, do(t, req{method: "PUT", path: path, as: &alice}), 204)
	expect(t, do(t, req{method: "PUT", path: path, as: &alice}), 204) // repeat is a no-op

	p := profile(t, &alice, bob.ID)
	if p.FollowersCount != 1 || !p.ViewerFollows || p.Handle == "" {
		t.Fatalf("bob seen by alice = %+v", p)
	}
	if a := profile(t, &bob, alice.ID); a.FollowingCount != 1 || a.ViewerFollows {
		t.Fatalf("alice seen by bob = %+v", a)
	}
	if n := outboxCount(t, "user.followed", "followee_id", bob.ID.String()); n != 1 {
		t.Fatalf("user.followed events = %d, want 1", n)
	}

	expect(t, do(t, req{method: "DELETE", path: path, as: &alice}), 204)
	if p := profile(t, &alice, bob.ID); p.FollowersCount != 0 || p.ViewerFollows {
		t.Fatalf("after unfollow = %+v", p)
	}

	self := do(t, req{method: "PUT", path: "/v1/users/" + alice.ID.String() + "/follow", as: &alice})
	expect(t, self, 422)
	missing := do(t, req{method: "PUT", path: "/v1/users/" + uuid.NewString() + "/follow", as: &alice})
	expect(t, missing, 404)
	missing.problem(t)
}

func TestBlockRemovesFollowsAndStopsNewOnes(t *testing.T) {
	alice, bob := signedUp(t), signedUp(t)
	expect(t, do(t, req{method: "PUT", path: "/v1/users/" + bob.ID.String() + "/follow", as: &alice}), 204)
	expect(t, do(t, req{method: "PUT", path: "/v1/users/" + alice.ID.String() + "/follow", as: &bob}), 204)

	expect(t, do(t, req{method: "PUT", path: "/v1/users/" + bob.ID.String() + "/block", as: &alice}), 204)
	p := profile(t, &alice, bob.ID)
	if !p.ViewerBlocks || p.ViewerFollows || p.FollowersCount != 0 || p.FollowingCount != 0 {
		t.Fatalf("after block = %+v", p)
	}
	r := do(t, req{method: "PUT", path: "/v1/users/" + alice.ID.String() + "/follow", as: &bob})
	expect(t, r, 403)
	r.problem(t)

	expect(t, do(t, req{method: "DELETE", path: "/v1/users/" + bob.ID.String() + "/block", as: &alice}), 204)
	expect(t, do(t, req{method: "PUT", path: "/v1/users/" + alice.ID.String() + "/follow", as: &bob}), 204)
}

func TestLikesSavesAndStats(t *testing.T) {
	creator, fan := signedUp(t), signedUp(t)
	vid := publishedVideo(t, &creator)
	base := "/v1/videos/" + vid.String()

	expect(t, do(t, req{method: "PUT", path: base + "/like", as: &fan}), 204)
	expect(t, do(t, req{method: "PUT", path: base + "/like", as: &fan}), 204)
	expect(t, do(t, req{method: "PUT", path: base + "/save", as: &fan}), 204)
	expect(t, do(t, req{method: "POST", path: base + "/comments", as: &fan, idem: uuid.NewString(), body: map[string]any{"body": "nice"}}), 201)

	s := videoStats(t, &fan, vid)
	if s.LikesCount != 1 || s.SavesCount != 1 || s.CommentsCount != 1 || !s.Liked || !s.Saved {
		t.Fatalf("fan stats = %+v", s)
	}
	if s := videoStats(t, &creator, vid); s.Liked || s.Saved || s.LikesCount != 1 {
		t.Fatalf("creator stats = %+v", s)
	}
	if p := profile(t, &fan, creator.ID); p.LikesCount != 1 {
		t.Fatalf("creator likes = %d, want 1", p.LikesCount)
	}
	if n := outboxCount(t, "video.liked", "video_id", vid.String()); n != 1 {
		t.Fatalf("video.liked events = %d, want 1", n)
	}

	expect(t, do(t, req{method: "DELETE", path: base + "/like", as: &fan}), 204)
	expect(t, do(t, req{method: "DELETE", path: base + "/save", as: &fan}), 204)
	if s := videoStats(t, &fan, vid); s.LikesCount != 0 || s.SavesCount != 0 || s.Liked || s.Saved {
		t.Fatalf("after undo = %+v", s)
	}

	// Unpublished videos take no likes, and other people cannot see them.
	draft := startUpload(t, &creator, 1000)
	expect(t, do(t, req{method: "PUT", path: "/v1/videos/" + draft.VideoId.String() + "/like", as: &creator}), 409)
	expect(t, do(t, req{method: "GET", path: "/v1/videos/" + draft.VideoId.String() + "/stats", as: &fan}), 404)
}

func TestUserVideosShowDraftsOnlyToTheCreator(t *testing.T) {
	creator, viewer := signedUp(t), signedUp(t)
	pub := publishedVideo(t, &creator)
	draft := startUpload(t, &creator, 1000)

	ids := func(as *user) map[uuid.UUID]bool {
		r := do(t, req{method: "GET", path: "/v1/users/" + creator.ID.String() + "/videos?limit=1", as: as})
		expect(t, r, 200)
		var page api.VideoPage
		r.json(t, &page)
		got := map[uuid.UUID]bool{}
		for _, v := range page.Items {
			got[v.Id] = true
		}
		for page.NextCursor != nil {
			r = do(t, req{method: "GET", path: "/v1/users/" + creator.ID.String() + "/videos?limit=1&cursor=" + *page.NextCursor, as: as})
			expect(t, r, 200)
			page = api.VideoPage{}
			r.json(t, &page)
			for _, v := range page.Items {
				got[v.Id] = true
			}
		}
		return got
	}
	if got := ids(&viewer); !got[pub] || got[draft.VideoId] || len(got) != 1 {
		t.Fatalf("viewer sees %v", got)
	}
	if got := ids(&creator); !got[pub] || !got[draft.VideoId] {
		t.Fatalf("creator sees %v", got)
	}
}

func report(t *testing.T, as *user, body map[string]any) (response, api.Report) {
	t.Helper()
	r := do(t, req{method: "POST", path: "/v1/reports", as: as, idem: uuid.NewString(), body: body})
	var rep api.Report
	if r.Status == 201 {
		r.json(t, &rep)
	}
	return r, rep
}

func TestReportValidationAndDeduplication(t *testing.T) {
	creator, reporter := signedUp(t), signedUp(t)
	vid := publishedVideo(t, &creator)

	r, first := report(t, &reporter, map[string]any{"target_type": "video", "target_id": vid, "reason": "Spam", "sub_reason": "Fake engagement", "details": "bots", "at_ms": 1500})
	expect(t, r, 201)
	if first.Status != api.ReportStatusOpen || first.AtMs == nil || *first.AtMs != 1500 || first.SubReason != "Fake engagement" {
		t.Fatalf("report = %+v", first)
	}
	// A second report on the same target while the first is open returns it.
	r, again := report(t, &reporter, map[string]any{"target_type": "video", "target_id": vid, "reason": "Other"})
	expect(t, r, 201)
	if again.Id != first.Id {
		t.Fatal("second open report on the same target created a new one")
	}

	for name, body := range map[string]map[string]any{
		"missing reason":   {"target_type": "video", "target_id": vid, "reason": " "},
		"details too long": {"target_type": "video", "target_id": vid, "reason": "Spam", "details": strings.Repeat("x", 301)},
	} {
		r, _ := report(t, &reporter, body)
		if r.Status != 400 {
			t.Errorf("%s: status %d, want 400: %s", name, r.Status, r.Body)
		}
	}
	// Business rules refuse well-formed requests with 422.
	r, _ = report(t, &reporter, map[string]any{"target_type": "user", "target_id": reporter.ID, "reason": "Spam"})
	expect(t, r, 422)
	r, _ = report(t, &reporter, map[string]any{"target_type": "comment", "target_id": uuid.New(), "reason": "Spam", "block": true})
	expect(t, r, 422)
	r, _ = report(t, &reporter, map[string]any{"target_type": "user", "target_id": uuid.New(), "reason": "Spam"})
	expect(t, r, 404)
	r, _ = report(t, &reporter, map[string]any{"target_type": "comment", "target_id": uuid.New(), "reason": "Spam"})
	expect(t, r, 404)

	mine := do(t, req{method: "GET", path: "/v1/reports/mine", as: &reporter})
	expect(t, mine, 200)
	var page api.ReportPage
	mine.json(t, &page)
	if len(page.Items) != 1 || page.Items[0].Id != first.Id {
		t.Fatalf("mine = %+v", page)
	}
	other := do(t, req{method: "GET", path: "/v1/reports/mine", as: &creator})
	var none api.ReportPage
	other.json(t, &none)
	if len(none.Items) != 0 {
		t.Fatal("a user sees another user's reports")
	}
}

func TestReportWithBlockBlocksTheCreator(t *testing.T) {
	creator, reporter := signedUp(t), signedUp(t)
	vid := publishedVideo(t, &creator)
	r, _ := report(t, &reporter, map[string]any{"target_type": "video", "target_id": vid, "reason": "Harassment", "block": true})
	expect(t, r, 201)
	if p := profile(t, &reporter, creator.ID); !p.ViewerBlocks {
		t.Fatal("reporting with block did not block the creator")
	}
}

func TestModeratorDecisionRemovesVideo(t *testing.T) {
	creator, reporter := signedUp(t), signedUp(t)
	mod := signedUp(t, withRoles(authz.RoleModerator), withMFA(time.Minute))
	staleMod := signedUp(t, withRoles(authz.RoleModerator))
	vid := publishedVideo(t, &creator)
	_, rep := report(t, &reporter, map[string]any{"target_type": "video", "target_id": vid, "reason": "Violence"})

	// Moderators need a recent MFA sign-in.
	expect(t, do(t, req{method: "GET", path: "/v1/moderation/reports", as: &staleMod}), 403)

	q := do(t, req{method: "GET", path: "/v1/moderation/reports?limit=100", as: &mod})
	expect(t, q, 200)
	var queue api.ModerationReportPage
	q.json(t, &queue)
	found := false
	for _, it := range queue.Items {
		if it.Id == rep.Id {
			found = it.ReporterId == reporter.ID
		}
	}
	if !found {
		t.Fatal("open report missing from the queue, or without its reporter")
	}

	decide := func(as *user, status string) response {
		return do(t, req{method: "POST", path: "/v1/moderation/reports/" + rep.Id.String() + "/decision", as: as,
			idem: uuid.NewString(), body: map[string]any{"status": status, "note": "graphic violence"}})
	}
	r := decide(&mod, "action_taken")
	expect(t, r, 200)
	var got api.ModerationReport
	r.json(t, &got)
	if got.Status != api.ReportStatusActionTaken || got.DecidedAt == nil || got.DecisionNote != "graphic violence" {
		t.Fatalf("decision = %+v", got)
	}
	expect(t, decide(&mod, "action_taken"), 200) // repeat is harmless
	expect(t, decide(&mod, "no_violation"), 409) // a different decision is not

	// The video is gone for everyone but stays visible to its creator.
	expect(t, do(t, req{method: "GET", path: "/v1/videos/" + vid.String(), as: &reporter}), 404)
	r = do(t, req{method: "GET", path: "/v1/videos/" + vid.String(), as: &creator})
	expect(t, r, 200)
	var v api.Video
	r.json(t, &v)
	if v.State != "removed" {
		t.Fatalf("video state = %s, want removed", v.State)
	}

	if rows := auditFor(t, "report", rep.Id); len(rows) != 1 {
		t.Fatalf("audit rows for the decision = %d, want 1", len(rows))
	}
	if n := outboxCount(t, "report.decided", "report_id", rep.Id.String()); n != 1 {
		t.Fatalf("report.decided events = %d, want 1", n)
	}
	// The reporter sees the outcome on their own list.
	mine := do(t, req{method: "GET", path: "/v1/reports/mine", as: &reporter})
	var page api.ReportPage
	mine.json(t, &page)
	if len(page.Items) != 1 || page.Items[0].Status != api.ReportStatusActionTaken {
		t.Fatalf("reporter's list = %+v", page)
	}
}

func TestCaseReviewStatsAndAuditTrail(t *testing.T) {
	creator, r1, r2 := signedUp(t), signedUp(t), signedUp(t)
	mod := signedUp(t, withRoles(authz.RoleModerator), withMFA(time.Minute))
	admin := signedUp(t, withRoles(authz.RoleAdmin), withMFA(time.Minute))
	vid := publishedVideo(t, &creator)
	_, a := report(t, &r1, map[string]any{"target_type": "video", "target_id": vid, "reason": "Spam or scams"})
	_, b := report(t, &r2, map[string]any{"target_type": "video", "target_id": vid, "reason": "Violence"})

	// One report, and every report on its target for the breakdown.
	r := do(t, req{method: "GET", path: "/v1/moderation/reports/" + a.Id.String(), as: &mod})
	expect(t, r, 200)
	var one api.ModerationReport
	r.json(t, &one)
	if one.Id != a.Id || one.ReporterId != r1.ID {
		t.Fatalf("report = %+v", one)
	}
	expect(t, do(t, req{method: "GET", path: "/v1/moderation/reports/" + uuid.NewString(), as: &mod}), 404)
	r = do(t, req{method: "GET", path: "/v1/moderation/targets/" + vid.String() + "/reports?limit=1", as: &mod})
	expect(t, r, 200)
	var pg api.ModerationReportPage
	r.json(t, &pg)
	if len(pg.Items) != 1 || pg.Items[0].Id != b.Id || pg.NextCursor == nil {
		t.Fatalf("first page = %+v", pg)
	}
	r = do(t, req{method: "GET", path: "/v1/moderation/targets/" + vid.String() + "/reports?limit=1&cursor=" + *pg.NextCursor, as: &mod})
	r.json(t, &pg)
	if len(pg.Items) != 1 || pg.Items[0].Id != a.Id {
		t.Fatalf("second page = %+v", pg)
	}

	// Stats count open reports and this hour's arrivals and decisions.
	stats := func() api.ModerationStats {
		r := do(t, req{method: "GET", path: "/v1/moderation/stats", as: &mod})
		expect(t, r, 200)
		var s api.ModerationStats
		r.json(t, &s)
		return s
	}
	before := stats()
	if before.Open < 2 || before.SlaMinutes != 240 || len(before.Hourly) != 24 || before.Hourly[23].Received < 2 {
		t.Fatalf("stats = %+v", before)
	}
	expect(t, do(t, req{method: "POST", path: "/v1/moderation/reports/" + a.Id.String() + "/decision", as: &mod,
		idem: uuid.NewString(), body: map[string]any{"status": "no_violation"}}), 200)
	after := stats()
	if after.Open != before.Open-1 || after.Decided24h != before.Decided24h+1 || after.Hourly[23].Decided != before.Hourly[23].Decided+1 ||
		after.MedianMinutesToDecision24h == nil {
		t.Fatalf("after decision: %+v (before %+v)", after, before)
	}

	// The decision is on the audit trail, filtered by subject; moderators
	// without the admin role cannot read it.
	expect(t, do(t, req{method: "GET", path: "/v1/admin/audit", as: &mod}), 403)
	r = do(t, req{method: "GET", path: "/v1/admin/audit?action=report.decided&subject_id=" + a.Id.String(), as: &admin})
	expect(t, r, 200)
	var trail api.AuditEventPage
	r.json(t, &trail)
	if len(trail.Items) != 1 || trail.Items[0].ActorId == nil || *trail.Items[0].ActorId != mod.ID ||
		trail.Items[0].Details["status"] != "no_violation" || len(trail.Items[0].Hash) != 64 {
		t.Fatalf("trail = %+v", trail)
	}
	expect(t, do(t, req{method: "GET", path: "/v1/admin/audit?action=Bad!", as: &admin}), 400)
}
