package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/content"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
)

// Post options: cover, location, audience, comments, schedule (ADR 0045).

// optionsVideo uploads and transcodes a video with post options; it
// returns the video ID and the video.uploaded payload.
func optionsVideo(t *testing.T, creator *user, opts map[string]any) (uuid.UUID, map[string]any) {
	t.Helper()
	b := map[string]any{"content_type": "video/mp4", "size_bytes": 2048, "caption": "options"}
	for k, v := range opts {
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
		DurationMS: 15000, Width: 720, Height: 1280})
	eventually(t, "video processed", func() bool {
		_, v := getVideo(t, creator, tk.VideoId)
		return v.State == api.VideoStatePublished || v.State == api.VideoStateScheduled
	})
	return tk.VideoId, payload
}

func befriend(t *testing.T, a, b *user) {
	t.Helper()
	expect(t, do(t, req{method: "PUT", path: "/v1/users/" + b.ID.String() + "/follow", as: a}), 204)
	expect(t, do(t, req{method: "PUT", path: "/v1/users/" + a.ID.String() + "/follow", as: b}), 204)
}

func TestPostAudienceAndComments(t *testing.T) {
	creator, friend, fan, stranger := signedUp(t), signedUp(t), signedUp(t), signedUp(t)
	befriend(t, &creator, &friend)
	// A fan follows the creator, who does not follow back: not a friend.
	expect(t, do(t, req{method: "PUT", path: "/v1/users/" + creator.ID.String() + "/follow", as: &fan}), 204)
	id, uploaded := optionsVideo(t, &creator, map[string]any{"audience": "friends", "allow_comments": false,
		"location": "  Addis   Ababa ", "cover_ms": 4200})
	if uploaded["cover_ms"] != float64(4200) {
		t.Fatalf("video.uploaded cover_ms = %v", uploaded["cover_ms"])
	}
	v := call[api.Video](t, req{method: "GET", path: "/v1/videos/" + id.String(), as: &creator}, 200)
	if *v.Audience != api.VideoAudienceFriends || *v.AllowComments || !*v.AllowDuet || *v.Location != "Addis Ababa" {
		t.Fatalf("video = %+v", v)
	}
	sees := func(as *user) int { return do(t, req{method: "GET", path: "/v1/videos/" + id.String(), as: as}).Status }
	if sees(&friend) != 200 || sees(&fan) != 404 || sees(&stranger) != 404 {
		t.Fatal("friends audience: wrong viewers")
	}
	listed := func(as *user) int {
		return len(call[api.VideoPage](t, req{method: "GET", path: "/v1/users/" + creator.ID.String() + "/videos", as: as}, 200).Items)
	}
	if listed(&friend) != 1 || listed(&stranger) != 0 || listed(&creator) != 1 {
		t.Fatal("friends audience: wrong profile grid")
	}
	// Not for everyone: the search index drops it.
	var aud string
	if err := pool.QueryRow(context.Background(), `SELECT payload->>'audience' FROM platform.outbox
		WHERE subject = 'video.published' AND payload->>'video_id' = $1`, id.String()).Scan(&aud); err != nil || aud != "friends" {
		t.Fatalf("video.published audience = %q, %v", aud, err)
	}
	r := do(t, req{method: "POST", path: "/v1/videos/" + id.String() + "/comments", as: &friend, idem: uuid.NewString(), body: map[string]string{"body": "hi"}})
	expect(t, r, 422)
	if p := r.problem(t); !strings.HasSuffix(p.Type, "comments-off") {
		t.Fatalf("problem = %+v", p)
	}

	// The creator opens it to everyone and turns comments on.
	v = call[api.Video](t, req{method: "PATCH", path: "/v1/videos/" + id.String(), as: &creator,
		body: map[string]any{"audience": "everyone", "allow_comments": true}}, 200)
	if *v.Audience != api.VideoAudienceEveryone || !*v.AllowComments || *v.Location != "Addis Ababa" {
		t.Fatalf("after patch: %+v", v)
	}
	if sees(&stranger) != 200 {
		t.Fatal("everyone audience: stranger cannot see")
	}
	expect(t, do(t, req{method: "POST", path: "/v1/videos/" + id.String() + "/comments", as: &stranger, idem: uuid.NewString(), body: map[string]string{"body": "hi"}}), 201)
	var update bool
	if err := pool.QueryRow(context.Background(), `SELECT bool_or((payload->>'update')::boolean) FROM platform.outbox
		WHERE subject = 'video.published' AND payload->>'video_id' = $1`, id.String()).Scan(&update); err != nil || !update {
		t.Fatalf("no video.published update after the audience change: %v", err)
	}
	// Only the creator edits; bad values are 400.
	expect(t, do(t, req{method: "PATCH", path: "/v1/videos/" + id.String(), as: &stranger, body: map[string]any{"location": "x"}}), 404)
	expect(t, do(t, req{method: "PATCH", path: "/v1/videos/" + id.String(), as: &creator, body: map[string]any{"audience": "fans"}}), 400)
	expect(t, do(t, req{method: "PATCH", path: "/v1/videos/" + id.String(), as: &creator, body: map[string]any{"location": strings.Repeat("x", 61)}}), 400)
	expect(t, do(t, req{method: "PATCH", path: "/v1/videos/" + id.String(), as: &creator, body: map[string]any{}}), 400)

	// Only me: nobody else, not even friends.
	mine, _ := optionsVideo(t, &creator, map[string]any{"audience": "only_me"})
	if do(t, req{method: "GET", path: "/v1/videos/" + mine.String(), as: &friend}).Status != 404 {
		t.Fatal("only_me video visible to a friend")
	}
}

func TestScheduledPost(t *testing.T) {
	creator, viewer := signedUp(t), signedUp(t)
	start := func(at time.Time) response {
		return do(t, req{method: "POST", path: "/v1/videos/uploads", as: &creator, idem: uuid.NewString(),
			body: map[string]any{"content_type": "video/mp4", "size_bytes": 2048, "publish_at": at.Format(time.RFC3339)}})
	}
	for _, bad := range []time.Time{time.Now().Add(5 * time.Minute), time.Now().Add(31 * 24 * time.Hour)} {
		r := start(bad)
		expect(t, r, 422)
		if p := r.problem(t); !strings.HasSuffix(p.Type, "schedule-out-of-range") {
			t.Fatalf("problem = %+v", p)
		}
	}
	at := time.Now().Add(2 * time.Hour).UTC().Truncate(time.Second)
	id, _ := optionsVideo(t, &creator, map[string]any{"publish_at": at.Format(time.RFC3339)})
	_, v := getVideo(t, &creator, id)
	if v.State != api.VideoStateScheduled || v.PublishAt == nil || !v.PublishAt.Equal(at) || v.PublishedAt != nil {
		t.Fatalf("scheduled video = %+v", v)
	}
	if do(t, req{method: "GET", path: "/v1/videos/" + id.String(), as: &viewer}).Status != 404 {
		t.Fatal("scheduled video visible before its time")
	}
	if n, err := content.PublishDue(context.Background(), pool, time.Now()); err != nil {
		t.Fatal(err)
	} else if n != 0 {
		// Other tests' videos are not scheduled before their time either.
		t.Fatalf("published %d videos early", n)
	}
	if _, err := content.PublishDue(context.Background(), pool, at.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	_, v = getVideo(t, &viewer, id)
	if v.State != api.VideoStatePublished || v.PublishedAt == nil || !v.PublishedAt.Equal(at) {
		t.Fatalf("after its time: %+v", v)
	}
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM platform.outbox
		WHERE subject = 'video.published' AND payload->>'video_id' = $1`, id.String()).Scan(&n); err != nil || n != 1 {
		t.Fatalf("video.published events = %d, %v", n, err)
	}
}
