package integration

import (
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
)

// The Following feed (ADR 0065): everyone followed, newest first, paged.
func TestFollowingFeed(t *testing.T) {
	a, b, stranger, me := signedUp(t), signedUp(t), signedUp(t), signedUp(t)
	feed := func(q string) api.VideoPage {
		return call[api.VideoPage](t, req{method: "GET", path: "/v1/feed/following" + q, as: &me}, 200)
	}
	if got := feed(""); len(got.Items) != 0 || got.NextCursor != nil {
		t.Fatalf("feed of someone who follows nobody = %v", listedVideos(got))
	}
	for _, u := range []user{a, b} {
		expect(t, do(t, req{method: "PUT", path: "/v1/users/" + u.ID.String() + "/follow", as: &me}), 204)
	}
	first, _ := optionsVideo(t, &a, nil)
	optionsVideo(t, &stranger, nil)
	friends, _ := optionsVideo(t, &a, map[string]any{"audience": "friends"})
	optionsVideo(t, &a, map[string]any{"audience": "only_me"})
	last, _ := optionsVideo(t, &b, map[string]any{"caption": "zebra time"})

	one := feed("?limit=1")
	if one.NextCursor == nil {
		t.Fatal("no second page")
	}
	two := feed("?limit=1&cursor=" + *one.NextCursor)
	if got := append(listedVideos(one), listedVideos(two)...); !slices.Equal(got, []uuid.UUID{last, first}) || two.NextCursor != nil {
		t.Fatalf("feed = %v, want %v", got, []uuid.UUID{last, first})
	}
	// Following each other adds the videos for friends.
	expect(t, do(t, req{method: "PUT", path: "/v1/users/" + me.ID.String() + "/follow", as: &a}), 204)
	if got := listedVideos(feed("")); !slices.Equal(got, []uuid.UUID{last, friends, first}) {
		t.Fatalf("feed with friends = %v", got)
	}
	// Muted keywords and unfollowing take videos out.
	changeSettings(t, &me, func(s *api.Settings) { s.Content.Keywords = []string{"zebra"} })
	expect(t, do(t, req{method: "DELETE", path: "/v1/users/" + a.ID.String() + "/follow", as: &me}), 204)
	if got := listedVideos(feed("")); len(got) != 0 {
		t.Fatalf("feed = %v, want none", got)
	}
}
