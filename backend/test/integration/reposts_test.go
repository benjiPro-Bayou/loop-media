package integration

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
)

// Reposts, post notifications, suggested accounts and sharing a video to a
// chat (ADR 0067).

func follow(t *testing.T, as *user, who uuid.UUID) {
	t.Helper()
	expect(t, do(t, req{method: "PUT", path: "/v1/users/" + who.String() + "/follow", as: as}), 204)
}

func TestReposts(t *testing.T) {
	a, b, c := signedUp(t), signedUp(t), signedUp(t)
	id := publishedVideo(t, &a)
	repost := "/v1/videos/" + id.String() + "/repost"
	reposts := func(as *user) []uuid.UUID {
		return listedVideos(call[api.VideoPage](t, req{method: "GET", path: "/v1/users/" + b.ID.String() + "/reposts", as: as}, 200))
	}
	expect(t, do(t, req{method: "PUT", path: repost, as: &b}), 204)
	expect(t, do(t, req{method: "PUT", path: repost, as: &b}), 204)
	if got := reposts(&c); !slices.Equal(got, []uuid.UUID{id}) {
		t.Fatalf("reposts = %v", got)
	}
	if s := call[api.VideoStats](t, req{method: "GET", path: "/v1/videos/" + id.String() + "/stats", as: &b}, 200); s.Reposted == nil || !*s.Reposted || *s.RepostsCount != 1 {
		t.Fatalf("stats = %+v", s)
	}
	expectProblem(t, do(t, req{method: "PUT", path: repost, as: &a}), 422, "self-action")
	friends, _ := optionsVideo(t, &a, map[string]any{"audience": "friends"})
	expect(t, do(t, req{method: "PUT", path: "/v1/videos/" + friends.String() + "/repost", as: &b}), 404)

	// A block hides the video from the list; undoing works all the same.
	expect(t, do(t, req{method: "PUT", path: "/v1/users/" + c.ID.String() + "/block", as: &a}), 204)
	if got := reposts(&c); len(got) != 0 {
		t.Fatalf("a blocked viewer sees %v", got)
	}
	expect(t, do(t, req{method: "DELETE", path: repost, as: &b}), 204)
	if got := reposts(&b); len(got) != 0 {
		t.Fatalf("reposts after undoing = %v", got)
	}
}

func TestPostNotifications(t *testing.T) {
	creator, fan, friend, quiet := signedUp(t), signedUp(t), signedUp(t), signedUp(t)
	bell := req{method: "PUT", path: "/v1/users/" + creator.ID.String() + "/post-notifications"}
	as := func(r req, u *user) req { r.as = u; return r }
	expectProblem(t, do(t, as(bell, &fan)), 422, "not-following")
	for _, u := range []*user{&fan, &friend, &quiet} {
		follow(t, u, creator.ID)
	}
	follow(t, &creator, friend.ID)
	expect(t, do(t, as(bell, &fan)), 204)
	expect(t, do(t, as(bell, &friend)), 204)
	if p := profile(t, &fan, creator.ID); p.ViewerNotified == nil || !*p.ViewerNotified {
		t.Fatalf("viewer_notified = %v", p.ViewerNotified)
	}
	posts := func(u *user) (out []uuid.UUID) {
		for _, n := range notificationsOf(t, u).Items {
			if n.Kind == "new_post" {
				out = append(out, *n.VideoId)
			}
		}
		return out
	}
	all, _ := optionsVideo(t, &creator, nil)
	some, _ := optionsVideo(t, &creator, map[string]any{"audience": "friends"})
	eventually(t, "both posts announced to the friend", func() bool { return len(posts(&friend)) == 2 })
	if got := posts(&friend); !slices.Contains(got, all) || !slices.Contains(got, some) {
		t.Fatalf("friend heard about %v", got)
	}
	eventually(t, "the public post announced to the fan", func() bool { return slices.Equal(posts(&fan), []uuid.UUID{all}) })
	if got := posts(&quiet); len(got) != 0 {
		t.Fatalf("someone who did not ask heard about %v", got)
	}
	// Unfollowing turns it off, also after following again.
	expect(t, do(t, req{method: "DELETE", path: "/v1/users/" + creator.ID.String() + "/follow", as: &fan}), 204)
	follow(t, &fan, creator.ID)
	if p := profile(t, &fan, creator.ID); *p.ViewerNotified {
		t.Fatal("still on after unfollowing")
	}
}

func TestSuggestedUsers(t *testing.T) {
	a, viewer, fan1, fan2 := signedUp(t), signedUp(t), signedUp(t), signedUp(t)
	most, less, known, shy := signedUp(t), signedUp(t), signedUp(t), signedUp(t)
	for _, f := range []*user{&fan1, &fan2} {
		for _, who := range []uuid.UUID{a.ID, most.ID, known.ID, shy.ID} {
			follow(t, f, who)
		}
	}
	follow(t, &fan1, less.ID)
	follow(t, &viewer, known.ID)
	s := call[map[string]any](t, req{method: "GET", path: "/v1/settings", as: &shy}, 200)
	settings := s["settings"].(map[string]any)
	settings["privacy"].(map[string]any)["suggest_account"] = false
	expect(t, do(t, req{method: "PUT", path: "/v1/settings", as: &shy, body: settings}), 200)
	got := listedUsers(call[api.UserPage](t, req{method: "GET", path: "/v1/users/" + a.ID.String() + "/suggestions", as: &viewer}, 200))
	if !slices.Equal(got, []uuid.UUID{most.ID, less.ID}) {
		t.Fatalf("suggested %v, want %v then %v", got, most.ID, less.ID)
	}
}

func TestShareVideoToChat(t *testing.T) {
	a, b, creator := signedUp(t), signedUp(t), signedUp(t)
	id := publishedVideo(t, &creator)
	hidden, _ := optionsVideo(t, &creator, map[string]any{"audience": "only_me"})
	conv := call[api.Conversation](t, req{method: "POST", path: "/v1/conversations", as: &a, idem: uuid.NewString(), body: map[string]any{"user_id": b.ID}}, 200)
	path := "/v1/conversations/" + conv.Id.String() + "/messages"
	send := func(video uuid.UUID) response {
		return do(t, req{method: "POST", path: path, as: &a, idem: uuid.NewString(), body: map[string]any{"body": "Shared a video", "video_id": video}})
	}
	r := send(id)
	expect(t, r, 201)
	var m api.Message
	if err := json.Unmarshal(r.Body, &m); err != nil || m.VideoId == nil || *m.VideoId != id {
		t.Fatalf("message = %s, %v", r.Body, err)
	}
	if got := call[api.MessagePage](t, req{method: "GET", path: path, as: &b}, 200); len(got.Items) != 1 || got.Items[0].VideoId == nil || *got.Items[0].VideoId != id {
		t.Fatalf("b reads %+v", got.Items)
	}
	expectProblem(t, send(hidden), 422, "video-unavailable")
	expectProblem(t, send(uuid.New()), 422, "video-unavailable")
}
