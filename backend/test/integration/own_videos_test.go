package integration

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/content"
)

// Deleting and editing own videos, and the lists of videos and people
// (ADR 0062).

func listedVideos(p api.VideoPage) []uuid.UUID {
	out := []uuid.UUID{}
	for _, v := range p.Items {
		out = append(out, v.Id)
	}
	return out
}

func listedUsers(p api.UserPage) []uuid.UUID {
	out := []uuid.UUID{}
	for _, u := range p.Items {
		out = append(out, u.Id)
	}
	return out
}

func TestDeleteOwnVideo(t *testing.T) {
	creator, other, mod := signedUp(t), signedUp(t), newUser(t, withRoles("moderator"), withMFA(time.Minute))
	id, _ := optionsVideo(t, &creator, nil)
	p := "/v1/videos/" + id.String()
	expect(t, do(t, req{method: "PUT", path: p + "/like", as: &other}), 204)

	expect(t, do(t, req{method: "DELETE", path: p}), 401)
	expect(t, do(t, req{method: "DELETE", path: p, as: &other}), 404)
	expect(t, do(t, req{method: "DELETE", path: p, as: &creator}), 204)
	// Gone for everyone, its creator included, and only once.
	expect(t, do(t, req{method: "GET", path: p, as: &creator}), 404)
	expect(t, do(t, req{method: "GET", path: p, as: &other}), 404)
	expect(t, do(t, req{method: "DELETE", path: p, as: &creator}), 404)
	if n := outboxCount(t, "video.removed", "video_id", id.String()); n != 1 {
		t.Fatalf("video.removed events = %d, want 1", n)
	}
	if got := call[api.VideoPage](t, req{method: "GET", path: "/v1/users/" + other.ID.String() + "/likes", as: &other}, 200); len(got.Items) != 0 {
		t.Fatalf("deleted video still in likes: %v", listedVideos(got))
	}
	// A moderator cannot bring it back.
	expect(t, do(t, req{method: "POST", path: "/v1/admin/videos/" + id.String() + "/restoration", as: &mod, body: map[string]any{"reason": "Appeal upheld"}}), 409)

	// The original goes after 30 days, once.
	if n, err := content.PurgeDeleted(context.Background(), pool, time.Now().Add(29*24*time.Hour)); err != nil || n != 0 {
		t.Fatalf("purged early: %d, %v", n, err)
	}
	if n, err := content.PurgeDeleted(context.Background(), pool, time.Now().Add(31*24*time.Hour)); err != nil || n < 1 {
		t.Fatalf("purged = %d, %v", n, err)
	}
	if n := outboxCount(t, "video.removed", "video_id", id.String()); n != 2 {
		t.Fatalf("video.removed events after the purge = %d, want 2", n)
	}
	if n, err := content.PurgeDeleted(context.Background(), pool, time.Now().Add(31*24*time.Hour)); err != nil || n != 0 {
		t.Fatalf("purged again: %d, %v", n, err)
	}
}

func TestEditCaption(t *testing.T) {
	creator, other := signedUp(t), signedUp(t)
	id, _ := optionsVideo(t, &creator, map[string]any{"caption": "before"})
	p := "/v1/videos/" + id.String()
	v := call[api.Video](t, req{method: "PATCH", path: p, as: &creator, body: map[string]any{"caption": "after #loop"}}, 200)
	if v.Caption != "after #loop" {
		t.Fatalf("caption = %q", v.Caption)
	}
	// Other options stay, and leaving the caption out keeps it.
	v = call[api.Video](t, req{method: "PATCH", path: p, as: &creator, body: map[string]any{"allow_comments": false}}, 200)
	if v.Caption != "after #loop" {
		t.Fatalf("caption after another edit = %q", v.Caption)
	}
	expect(t, do(t, req{method: "PATCH", path: p, as: &other, body: map[string]any{"caption": "mine now"}}), 404)
	// Search hears about the new caption.
	if n := outboxCount(t, "video.published", "caption", "after #loop"); n != 1 {
		t.Fatalf("video.published with the new caption = %d, want 1", n)
	}
}

func TestLikedAndSavedLists(t *testing.T) {
	creator, fan, visitor := signedUp(t), signedUp(t), signedUp(t)
	var want []uuid.UUID
	for range 3 {
		id, _ := optionsVideo(t, &creator, nil)
		expect(t, do(t, req{method: "PUT", path: "/v1/videos/" + id.String() + "/like", as: &fan}), 204)
		expect(t, do(t, req{method: "PUT", path: "/v1/videos/" + id.String() + "/save", as: &fan}), 204)
		want = append([]uuid.UUID{id}, want...) // latest first
	}
	likes := "/v1/users/" + fan.ID.String() + "/likes"
	for _, p := range []string{likes, "/v1/users/me/saves"} {
		one := call[api.VideoPage](t, req{method: "GET", path: p + "?limit=2", as: &fan}, 200)
		if one.NextCursor == nil {
			t.Fatalf("%s: no next page", p)
		}
		two := call[api.VideoPage](t, req{method: "GET", path: p + "?limit=2&cursor=" + *one.NextCursor, as: &fan}, 200)
		if got := append(listedVideos(one), listedVideos(two)...); !slices.Equal(got, want) || two.NextCursor != nil {
			t.Fatalf("%s = %v, want %v", p, got, want)
		}
	}
	// Likes are private until their owner shows them.
	if got := call[api.VideoPage](t, req{method: "GET", path: likes, as: &visitor}, 200); len(got.Items) != 0 {
		t.Fatal("likes shown to others by default")
	}
	s := call[api.AccountSettings](t, req{method: "GET", path: "/v1/settings", as: &fan}, 200)
	s.Settings.Privacy.LikedVideosPublic = true
	expect(t, do(t, req{method: "PUT", path: "/v1/settings", as: &fan, body: s.Settings}), 200)
	if got := call[api.VideoPage](t, req{method: "GET", path: likes, as: &visitor}, 200); !slices.Equal(listedVideos(got), want) {
		t.Fatalf("public likes = %v", listedVideos(got))
	}
	// A video that turned private leaves the list; a block hides all.
	expect(t, do(t, req{method: "PATCH", path: "/v1/videos/" + want[0].String(), as: &creator, body: map[string]any{"audience": "only_me"}}), 200)
	if got := call[api.VideoPage](t, req{method: "GET", path: likes, as: &fan}, 200); !slices.Equal(listedVideos(got), want[1:]) {
		t.Fatalf("likes with a private video = %v", listedVideos(got))
	}
	expect(t, do(t, req{method: "PUT", path: "/v1/users/" + fan.ID.String() + "/block", as: &creator}), 204)
	if got := call[api.VideoPage](t, req{method: "GET", path: likes, as: &fan}, 200); len(got.Items) != 0 {
		t.Fatalf("likes of a creator who blocked the caller = %v", listedVideos(got))
	}
}

func TestPeopleLists(t *testing.T) {
	a, b, c := signedUp(t), signedUp(t), signedUp(t)
	expect(t, do(t, req{method: "PUT", path: "/v1/users/" + a.ID.String() + "/follow", as: &b}), 204)
	expect(t, do(t, req{method: "PUT", path: "/v1/users/" + a.ID.String() + "/follow", as: &c}), 204)
	followers, following := "/v1/users/"+a.ID.String()+"/followers", "/v1/users/"+b.ID.String()+"/following"
	if got := listedUsers(call[api.UserPage](t, req{method: "GET", path: followers, as: &b}, 200)); !slices.Equal(got, []uuid.UUID{c.ID, b.ID}) {
		t.Fatalf("followers = %v", got)
	}
	if got := listedUsers(call[api.UserPage](t, req{method: "GET", path: following, as: &a}, 200)); !slices.Equal(got, []uuid.UUID{a.ID}) {
		t.Fatalf("following = %v", got)
	}
	expect(t, do(t, req{method: "GET", path: "/v1/users/" + uuid.NewString() + "/followers", as: &a}), 404)

	// Blocks: only the caller's own, and the lists close both ways.
	expect(t, do(t, req{method: "PUT", path: "/v1/users/" + c.ID.String() + "/block", as: &a}), 204)
	if got := listedUsers(call[api.UserPage](t, req{method: "GET", path: "/v1/users/me/blocks", as: &a}, 200)); !slices.Equal(got, []uuid.UUID{c.ID}) {
		t.Fatalf("blocks = %v", got)
	}
	if got := listedUsers(call[api.UserPage](t, req{method: "GET", path: "/v1/users/me/blocks", as: &c}, 200)); len(got) != 0 {
		t.Fatalf("the blocked person sees %v", got)
	}
	if got := listedUsers(call[api.UserPage](t, req{method: "GET", path: followers, as: &c}, 200)); len(got) != 0 {
		t.Fatalf("followers shown to a blocked person: %v", got)
	}
}
