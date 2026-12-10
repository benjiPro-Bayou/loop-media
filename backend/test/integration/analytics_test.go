package integration

import (
	"testing"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
)

func TestCreatorAnalytics(t *testing.T) {
	creator, fan, other := signedUp(t), signedUp(t), signedUp(t)
	video := publishedVideo(t, &creator)
	views := "/v1/videos/" + video.String() + "/views"
	view := func(as *user, source string, ms int) response {
		return do(t, req{method: "POST", path: views, as: as, body: map[string]any{"source": source, "watched_ms": ms}})
	}

	// One view per viewer and window; a later report only raises watch time.
	expect(t, view(&fan, "feed", 3000), 204)
	expect(t, view(&fan, "feed", 9000), 204)
	expect(t, view(&other, "profile", 1000), 204)
	expect(t, view(&creator, "feed", 5000), 204) // own views are not counted
	expect(t, view(&fan, "tv", 1000), 400)
	expect(t, view(&fan, "feed", -1), 400)
	expect(t, do(t, req{method: "POST", path: "/v1/videos/" + uuid.NewString() + "/views", as: &fan, body: map[string]any{"source": "feed", "watched_ms": 1}}), 404)
	unpublished := startUpload(t, &creator, 1000)
	expect(t, do(t, req{method: "POST", path: "/v1/videos/" + unpublished.VideoId.String() + "/views", as: &fan, body: map[string]any{"source": "feed", "watched_ms": 1}}), 404) // not visible to others until published

	profileViews := "/v1/users/" + creator.ID.String() + "/profile-views"
	expect(t, do(t, req{method: "POST", path: profileViews, as: &fan}), 204)
	expect(t, do(t, req{method: "POST", path: profileViews, as: &fan}), 204)
	expect(t, do(t, req{method: "POST", path: profileViews, as: &creator}), 204)
	expect(t, do(t, req{method: "POST", path: "/v1/users/" + uuid.NewString() + "/profile-views", as: &fan}), 404)

	// Likes, comments and follows arrive through events.
	expect(t, do(t, req{method: "PUT", path: "/v1/videos/" + video.String() + "/like", as: &fan}), 204)
	expect(t, do(t, req{method: "PUT", path: "/v1/videos/" + video.String() + "/like", as: &creator}), 204) // own like: not counted
	expect(t, do(t, req{method: "PUT", path: "/v1/users/" + creator.ID.String() + "/follow", as: &fan}), 204)
	expect(t, do(t, req{method: "POST", path: "/v1/videos/" + video.String() + "/comments", as: &other, idem: uuid.NewString(), body: map[string]any{"body": "great"}}), 201)

	var a api.CreatorAnalytics
	eventually(t, "analytics from events", func() bool {
		a = liveCall[api.CreatorAnalytics](t, req{method: "GET", path: "/v1/analytics/overview?days=7", as: &creator}, 200)
		return a.Likes.Value == 1 && a.NewFollowers.Value == 1 && a.Comments.Value == 1
	})
	if a.Days != 7 || len(a.Daily) != 7 || a.VideoViews.Value != 2 || a.ProfileViews.Value != 1 || a.AvgWatchMs != 5000 {
		t.Fatalf("overview = %+v", a)
	}
	today := a.Daily[6]
	if today.Views != 2 || today.Likes != 1 || today.Follows != 1 || today.Comments != 1 {
		t.Fatalf("today = %+v", today)
	}
	if len(a.Sources) != 2 || len(a.TopVideos) != 1 || a.TopVideos[0].VideoId != video || a.TopVideos[0].Views != 2 {
		t.Fatalf("sources = %+v top = %+v", a.Sources, a.TopVideos)
	}
	// Figures are the caller's own.
	mine := liveCall[api.CreatorAnalytics](t, req{method: "GET", path: "/v1/analytics/overview?days=28", as: &fan}, 200)
	if mine.VideoViews.Value != 0 || len(mine.Daily) != 28 {
		t.Fatalf("fan = %+v", mine)
	}
	expect(t, do(t, req{method: "GET", path: "/v1/analytics/overview?days=5", as: &creator}), 400)
}
