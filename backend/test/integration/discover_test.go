package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/live"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
)

// Discover, sounds, profile extras and playlists (ADR 0041).

func call[T any](t *testing.T, r req, status int) T {
	t.Helper()
	res := do(t, r)
	expect(t, res, status)
	var v T
	if len(res.Body) > 0 {
		res.json(t, &v)
	}
	return v
}

func TestProfileBioAndLink(t *testing.T) {
	u, viewer := signedUp(t), signedUp(t)
	me := call[api.User](t, req{method: "PATCH", path: "/v1/users/me", as: &u,
		body: map[string]any{"bio": "  one-pan dinners  ", "link": "nadia.example/book", "display_name": "Nadia J"}}, 200)
	if *me.Bio != "one-pan dinners" || me.Link == nil || *me.Link != "https://nadia.example/book" || me.DisplayName != "Nadia J" {
		t.Fatalf("me = %+v", me)
	}
	p := call[api.UserProfile](t, req{method: "GET", path: "/v1/users/" + u.ID.String(), as: &viewer}, 200)
	if *p.Bio != "one-pan dinners" || *p.Link != "https://nadia.example/book" {
		t.Fatalf("profile = %+v", p)
	}
	for _, bad := range []map[string]any{
		{"link": "http://plain.example"}, {"link": "https://user:pw@x.example"}, {"bio": strings.Repeat("x", 81)}, {"display_name": " "},
	} {
		expect(t, do(t, req{method: "PATCH", path: "/v1/users/me", as: &u, body: bad}), 400)
	}
	// Leaving fields out keeps them; "" removes the link.
	me = call[api.User](t, req{method: "PATCH", path: "/v1/users/me", as: &u, body: map[string]any{"link": ""}}, 200)
	if me.Link != nil || *me.Bio != "one-pan dinners" || me.DisplayName != "Nadia J" {
		t.Fatalf("after clearing the link: %+v", me)
	}
}

// soundVideo uploads, completes and transcodes a video with sound;
// body adds fields to the upload request.
func soundVideo(t *testing.T, creator *user, body map[string]any) (uuid.UUID, map[string]any) {
	t.Helper()
	b := map[string]any{"content_type": "video/mp4", "size_bytes": 2048, "caption": "made with a sound"}
	for k, v := range body {
		b[k] = v
	}
	tk := call[api.UploadTicket](t, req{method: "POST", path: "/v1/videos/uploads", as: creator, idem: uuid.NewString(), body: b}, 201)
	objects.put("videos/"+tk.VideoId.String()+"/original", 2048)
	expect(t, do(t, req{method: "POST", path: fmt.Sprintf("/v1/videos/%s/complete", tk.VideoId), as: creator}), 202)
	var raw []byte
	if err := pool.QueryRow(context.Background(),
		`SELECT payload FROM platform.outbox WHERE subject = 'video.uploaded' AND payload->>'video_id' = $1`, tk.VideoId.String()).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	_ = json.Unmarshal(raw, &payload)
	prefix := "videos/" + tk.VideoId.String() + "/" + payload["media_token"].(string)
	mediaResult(t, events.SubjectMediaTranscoded, tk.VideoId, events.MediaTranscoded{VideoID: tk.VideoId, Prefix: prefix,
		DurationMS: 15000, Width: 720, Height: 1280, AudioKey: prefix + "/audio.m4a"})
	eventually(t, "video published", func() bool { _, v := getVideo(t, creator, tk.VideoId); return v.State == api.VideoStatePublished })
	return tk.VideoId, payload
}

func TestSoundsAndTrends(t *testing.T) {
	creator, other := signedUp(t), signedUp(t)
	handle := "u" + creator.ID.String()[:8]
	src, _ := soundVideo(t, &creator, nil)
	_, v := getVideo(t, &other, src)
	if v.SoundId == nil {
		t.Fatal("published video has no original sound")
	}
	soundID := *v.SoundId
	s := call[api.Sound](t, req{method: "GET", path: "/v1/sounds/" + soundID.String(), as: &other}, 200)
	if s.Title != "original sound - @"+handle || s.OwnerId != creator.ID || s.SourceVideoId != src || s.VideoCount != 1 || s.DurationMs != 15000 ||
		s.AudioUrl == nil || !strings.HasSuffix(*s.AudioUrl, "/audio.m4a") || !strings.HasPrefix(*s.AudioUrl, mediaBase+"/videos/"+src.String()+"/") {
		t.Fatalf("sound = %+v", s)
	}

	// Another creator records over it: the worker is told which audio to
	// use, and the new video makes no sound of its own.
	used, payload := soundVideo(t, &other, map[string]any{"sound_id": soundID})
	snd, _ := payload["sound"].(map[string]any)
	if snd == nil || snd["audio_key"] != strings.TrimPrefix(*s.AudioUrl, mediaBase+"/") {
		t.Fatalf("video.uploaded sound = %v", payload["sound"])
	}
	if _, uv := getVideo(t, &other, used); uv.SoundId == nil || *uv.SoundId != soundID {
		t.Fatalf("video using the sound = %+v", uv)
	}
	var own int
	_ = pool.QueryRow(context.Background(), `SELECT count(*) FROM content.sounds WHERE source_video_id = $1`, used).Scan(&own)
	if own != 0 {
		t.Fatal("a video made with a picked sound got its own sound too")
	}
	vids := call[api.VideoPage](t, req{method: "GET", path: "/v1/sounds/" + soundID.String() + "/videos", as: &creator}, 200)
	if len(vids.Items) != 2 || vids.Items[0].Id != used {
		t.Fatalf("sound videos = %+v", vids.Items)
	}
	// An unknown sound is refused at upload.
	expect(t, do(t, req{method: "POST", path: "/v1/videos/uploads", as: &other, idem: uuid.NewString(),
		body: map[string]any{"content_type": "video/mp4", "size_bytes": 10, "sound_id": uuid.NewString()}}), 422)

	// Found by the creator's handle; most used first in trends.
	found := call[api.SoundPage](t, req{method: "GET", path: "/v1/search/sounds?q=" + url.QueryEscape("@"+handle), as: &other}, 200)
	if len(found.Items) != 1 || found.Items[0].Id != soundID || found.Items[0].VideoCount != 2 {
		t.Fatalf("sound search = %+v", found.Items)
	}
	if p := call[api.SoundPage](t, req{method: "GET", path: "/v1/search/sounds?q=%25", as: &other}, 200); len(p.Items) > 0 {
		for _, x := range p.Items {
			if !strings.Contains(x.Title, "%") {
				t.Fatalf("%% matched %q", x.Title)
			}
		}
	}
	tr := call[api.Trends](t, req{method: "GET", path: "/v1/discover/trends", as: &other}, 200)
	if len(tr.Sounds) == 0 {
		t.Fatal("no trending sounds")
	}
	rank := -1
	for i, x := range tr.Sounds {
		if x.Id == soundID {
			rank = i
		}
	}
	if rank < 0 || tr.Sounds[rank].VideoCount != 2 {
		t.Fatalf("trending sounds = %+v", tr.Sounds)
	}

	// Removing the source video unlists the sound.
	mod := signedUp(t, withRoles(authz.RoleModerator), withMFA(0))
	expect(t, do(t, req{method: "PUT", path: "/v1/admin/videos/" + src.String() + "/removal", as: &mod,
		body: map[string]any{"reason": "Spam or scams", "strike": false}}), 200)
	expect(t, do(t, req{method: "GET", path: "/v1/sounds/" + soundID.String(), as: &other}), 404)
}

func TestTrendingHashtags(t *testing.T) {
	creator, viewer := signedUp(t), signedUp(t)
	tag := word()
	for range 3 {
		soundVideo(t, &creator, map[string]any{"caption": "dinner #" + strings.ToUpper(tag)})
	}
	eventually(t, "hashtag trending", func() bool {
		tr := call[api.Trends](t, req{method: "GET", path: "/v1/discover/trends", as: &viewer}, 200)
		for _, h := range tr.Hashtags {
			if h.Tag == tag && h.VideoCount == 3 {
				return true
			}
		}
		return false
	})
}

func TestLiveSearch(t *testing.T) {
	creator, viewer := signedUp(t, withName("Walnut Carver "+word())), signedUp(t)
	topic := word()
	setup := call[api.LiveStreamSetup](t, req{method: "POST", path: "/v1/live/streams", as: &creator, idem: uuid.NewString(),
		body: map[string]any{"title": "Sanding a " + topic + " table", "topic": "DIY"}}, 201)
	admit := liveSvc(authz.StepUpPolicy{}, live.Deps{})
	if v, err := admit.Admit(context.Background(), live.Admission{Direction: "incoming", Status: "opening", URL: "rtmp://ome:1935/app/" + setup.StreamKey}); err != nil || !v.Allowed {
		t.Fatalf("admit: %+v %v", v, err)
	}
	has := func(q string) bool {
		p := call[api.LiveStreamPage](t, req{method: "GET", path: "/v1/search/live?q=" + url.QueryEscape(q), as: &viewer}, 200)
		for _, s := range p.Items {
			if s.Id == setup.Stream.Id {
				return true
			}
		}
		return false
	}
	if !has(strings.ToUpper(topic)) {
		t.Fatal("stream not found by title")
	}
	eventually(t, "stream found by creator handle", func() bool { return has("@u" + creator.ID.String()[:8]) })
	if has(word()) {
		t.Fatal("unrelated query matched")
	}
	expect(t, do(t, req{method: "POST", path: "/v1/live/streams/" + setup.Stream.Id.String() + "/end", as: &creator}), 200)
	if has(topic) {
		t.Fatal("ended stream still found")
	}
}

func TestPlaylists(t *testing.T) {
	owner, other := signedUp(t), signedUp(t)
	pl := call[api.Playlist](t, req{method: "POST", path: "/v1/playlists", as: &owner, idem: uuid.NewString(), body: map[string]any{"name": " Weeknight "}}, 201)
	if pl.Name != "Weeknight" || pl.VideoCount != 0 || pl.OwnerId != owner.ID {
		t.Fatalf("playlist = %+v", pl)
	}
	path := "/v1/playlists/" + pl.Id.String()
	mine, _ := soundVideo(t, &owner, nil)
	theirs, _ := soundVideo(t, &other, nil)
	draft := startUpload(t, &owner, 10).VideoId

	pl = call[api.Playlist](t, req{method: "PUT", path: path + "/videos/" + mine.String(), as: &owner}, 200)
	pl = call[api.Playlist](t, req{method: "PUT", path: path + "/videos/" + mine.String(), as: &owner}, 200) // repeat
	if pl.VideoCount != 1 {
		t.Fatalf("after add: %+v", pl)
	}
	expect(t, do(t, req{method: "PUT", path: path + "/videos/" + theirs.String(), as: &owner}), 404)
	expect(t, do(t, req{method: "PUT", path: path + "/videos/" + draft.String(), as: &owner}), 422)
	expect(t, do(t, req{method: "PUT", path: path + "/videos/" + theirs.String(), as: &other}), 404)
	expect(t, do(t, req{method: "PATCH", path: path, as: &other, body: map[string]any{"name": "Mine now"}}), 404)

	list := call[api.PlaylistPage](t, req{method: "GET", path: "/v1/users/" + owner.ID.String() + "/playlists", as: &other}, 200)
	if len(list.Items) != 1 || list.Items[0].VideoCount != 1 {
		t.Fatalf("playlists = %+v", list.Items)
	}
	vids := call[api.VideoPage](t, req{method: "GET", path: path + "/videos", as: &other}, 200)
	if len(vids.Items) != 1 || vids.Items[0].Id != mine {
		t.Fatalf("playlist videos = %+v", vids.Items)
	}
	if g := call[api.Playlist](t, req{method: "GET", path: path, as: &other}, 200); g.Name != "Weeknight" || g.VideoCount != 1 {
		t.Fatalf("get = %+v", g)
	}
	if r := call[api.Playlist](t, req{method: "PATCH", path: path, as: &owner, body: map[string]any{"name": "Desserts"}}, 200); r.Name != "Desserts" || r.VideoCount != 1 {
		t.Fatalf("renamed = %+v", r)
	}
	if r := call[api.Playlist](t, req{method: "DELETE", path: path + "/videos/" + mine.String(), as: &owner}, 200); r.VideoCount != 0 {
		t.Fatalf("after remove = %+v", r)
	}
	expect(t, do(t, req{method: "DELETE", path: path, as: &other}), 404)
	expect(t, do(t, req{method: "DELETE", path: path, as: &owner}), 204)
	expect(t, do(t, req{method: "GET", path: path + "/videos", as: &owner}), 404)
	expect(t, do(t, req{method: "GET", path: "/v1/users/" + uuid.NewString() + "/playlists", as: &owner}), 404)
}
