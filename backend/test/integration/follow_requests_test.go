package integration

import (
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
)

// Private accounts approve their followers (ADR 0063).
func TestFollowRequests(t *testing.T) {
	owner, fan, other := signedUp(t), signedUp(t), signedUp(t)
	vid := publishedVideo(t, &owner)
	changeSettings(t, &owner, func(s *api.Settings) { s.Privacy.PrivateAccount = true })
	follow, waiting := "/v1/users/"+owner.ID.String()+"/follow", "/v1/users/me/follow-requests"
	requests := func() []uuid.UUID {
		return listedUsers(call[api.UserPage](t, req{method: "GET", path: waiting, as: &owner}, 200))
	}

	// Asking twice makes one request; it is not a follow yet.
	expect(t, do(t, req{method: "PUT", path: follow, as: &fan}), 202)
	expect(t, do(t, req{method: "PUT", path: follow, as: &fan}), 202)
	expect(t, do(t, req{method: "PUT", path: follow, as: &other}), 202)
	if n := outboxCount(t, "follow.requested", "follower_id", fan.ID.String()); n != 1 {
		t.Fatalf("follow.requested events = %d, want 1", n)
	}
	if got := requests(); !slices.Equal(got, []uuid.UUID{other.ID, fan.ID}) {
		t.Fatalf("requests = %v", got)
	}
	if p := profile(t, &fan, owner.ID); p.ViewerFollows || !*p.ViewerRequested || p.FollowersCount != 0 {
		t.Fatalf("profile while waiting = %+v", p)
	}
	expect(t, do(t, req{method: "GET", path: "/v1/videos/" + vid.String(), as: &fan}), 404)
	expect(t, do(t, req{method: "PUT", path: "/v1/videos/" + vid.String() + "/like", as: &fan}), 404)

	// Accepted: they follow and see the videos. Accepting twice is fine.
	expect(t, do(t, req{method: "PUT", path: waiting + "/" + fan.ID.String(), as: &owner}), 204)
	expect(t, do(t, req{method: "PUT", path: waiting + "/" + fan.ID.String(), as: &owner}), 204)
	if p := profile(t, &fan, owner.ID); !p.ViewerFollows || *p.ViewerRequested || p.FollowersCount != 1 {
		t.Fatalf("profile once accepted = %+v", p)
	}
	expect(t, do(t, req{method: "GET", path: "/v1/videos/" + vid.String(), as: &fan}), 200)
	if n := outboxCount(t, "user.followed", "follower_id", fan.ID.String()); n != 1 {
		t.Fatalf("user.followed events = %d, want 1", n)
	}
	expect(t, do(t, req{method: "PUT", path: follow, as: &fan}), 204)

	// Both hear about it, and accepting is not a "new follower" to the owner.
	notified := func(u *user, kind string, actor uuid.UUID) func() bool {
		return func() bool {
			return slices.ContainsFunc(notificationsOf(t, u).Items, func(n api.Notification) bool {
				return string(n.Kind) == kind && n.ActorId != nil && *n.ActorId == actor
			})
		}
	}
	eventually(t, "the request notification", notified(&owner, "follow_request", fan.ID))
	eventually(t, "the acceptance notification", notified(&fan, "follow_accepted", owner.ID))
	if notified(&owner, "follow", fan.ID)() {
		t.Fatal("owner told about a follower they let in")
	}

	// Declined, then withdrawn: neither can be accepted afterwards.
	expect(t, do(t, req{method: "DELETE", path: waiting + "/" + other.ID.String(), as: &owner}), 204)
	expect(t, do(t, req{method: "PUT", path: waiting + "/" + other.ID.String(), as: &owner}), 404)
	expect(t, do(t, req{method: "PUT", path: follow, as: &other}), 202)
	expect(t, do(t, req{method: "DELETE", path: follow, as: &other}), 204)
	expect(t, do(t, req{method: "PUT", path: waiting + "/" + other.ID.String(), as: &owner}), 404)

	// Removing a follower ends their access.
	expect(t, do(t, req{method: "DELETE", path: "/v1/users/me/followers/" + fan.ID.String(), as: &owner}), 204)
	expect(t, do(t, req{method: "GET", path: "/v1/videos/" + vid.String(), as: &fan}), 404)

	// A block withdraws the request; going public accepts the rest.
	expect(t, do(t, req{method: "PUT", path: follow, as: &fan}), 202)
	expect(t, do(t, req{method: "PUT", path: follow, as: &other}), 202)
	expect(t, do(t, req{method: "PUT", path: "/v1/users/" + other.ID.String() + "/block", as: &owner}), 204)
	if got := requests(); !slices.Equal(got, []uuid.UUID{fan.ID}) {
		t.Fatalf("requests after a block = %v", got)
	}
	changeSettings(t, &owner, func(s *api.Settings) { s.Privacy.PrivateAccount = false })
	if p := profile(t, &fan, owner.ID); !p.ViewerFollows || len(requests()) != 0 {
		t.Fatalf("profile once public = %+v", p)
	}
}

// A private account's videos stay out of every shared list.
func TestPrivateVideosStayOut(t *testing.T) {
	owner, fan, stranger := signedUp(t), signedUp(t), signedUp(t)
	expect(t, do(t, req{method: "PUT", path: "/v1/users/" + owner.ID.String() + "/follow", as: &fan}), 204)
	vid := publishedVideo(t, &owner)
	list := call[api.Playlist](t, req{method: "POST", path: "/v1/playlists", as: &owner, idem: uuid.NewString(), body: map[string]any{"name": "Mine"}}, 201)
	expect(t, do(t, req{method: "PUT", path: "/v1/playlists/" + list.Id.String() + "/videos/" + vid.String(), as: &owner}), 200)
	changeSettings(t, &owner, func(s *api.Settings) { s.Privacy.PrivateAccount = true })

	for _, ranked := range []bool{false, true} {
		was := rankingOff.Swap(!ranked)
		for _, c := range []struct {
			as   *user
			want bool
		}{{&owner, true}, {&fan, true}, {&stranger, false}} {
			for _, p := range []string{"/v1/feed?limit=50", "/v1/playlists/" + list.Id.String() + "/videos"} {
				got := listedVideos(call[api.VideoPage](t, req{method: "GET", path: p, as: c.as}, 200))
				if slices.Contains(got, vid) != c.want {
					t.Errorf("ranked=%v %s: shown = %v, want %v", ranked, p, !c.want, c.want)
				}
			}
		}
		rankingOff.Store(was)
	}
}
