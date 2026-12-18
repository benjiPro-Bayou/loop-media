package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
)

// transcodedVideo is a published video with renditions, as a Duet or
// Stitch needs.
func transcodedVideo(t *testing.T, creator *user) uuid.UUID {
	t.Helper()
	id := publishedVideo(t, creator)
	if _, err := pool.Exec(context.Background(), `UPDATE content.videos SET media_prefix = 'videos/' || id || '/' || media_token,
		duration_ms = 4000, width = 720, height = 1280 WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	return id
}

// Duet and Stitch (ADR 0047): who may remix what, and what the media
// worker is told.
func TestDuetAndStitch(t *testing.T) {
	owner, fan, other := signedUp(t), signedUp(t), signedUp(t)
	src := transcodedVideo(t, &owner)
	start := func(as *user, remix map[string]any) response {
		return do(t, req{method: "POST", path: "/v1/videos/uploads", as: as, idem: uuid.NewString(),
			body: map[string]any{"content_type": "video/mp4", "size_bytes": 4096, "remix": remix}})
	}
	problem := func(r response, status int, code string) {
		t.Helper()
		expect(t, r, status)
		if p := r.problem(t); !strings.HasSuffix(p.Type, code) {
			t.Fatalf("problem = %+v, want %s", p, code)
		}
	}

	// A Duet: stored, shown on the video, and handed to the worker with
	// the source's renditions.
	r := start(&fan, map[string]any{"video_id": src, "kind": "duet", "layout": "react", "swap": true})
	expect(t, r, 201)
	var tk api.UploadTicket
	r.json(t, &tk)
	objects.put("videos/"+tk.VideoId.String()+"/original", 4096)
	expect(t, do(t, req{method: "POST", path: fmt.Sprintf("/v1/videos/%s/complete", tk.VideoId), as: &fan}), 202)
	var raw []byte
	if err := pool.QueryRow(context.Background(), `SELECT payload->'remix' FROM platform.outbox
		WHERE subject = 'video.uploaded' AND payload->>'video_id' = $1`, tk.VideoId.String()).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var rm map[string]any
	_ = json.Unmarshal(raw, &rm)
	if rm["kind"] != "duet" || rm["layout"] != "react" || rm["swap"] != true || !strings.HasPrefix(fmt.Sprint(rm["source_prefix"]), "videos/"+src.String()+"/") {
		t.Fatalf("video.uploaded remix = %s", raw)
	}
	v := call[api.Video](t, req{method: "GET", path: "/v1/videos/" + tk.VideoId.String(), as: &fan}, 200)
	if v.Remix == nil || v.Remix.VideoId != src || v.Remix.Kind != "duet" {
		t.Fatalf("video remix = %+v", v.Remix)
	}

	// Stitch length is clamped by the schema.
	expect(t, start(&fan, map[string]any{"video_id": src, "kind": "stitch", "stitch_ms": 9000}), 400)
	expect(t, start(&fan, map[string]any{"video_id": src, "kind": "stitch", "stitch_ms": 3000}), 201)
	// Only videos can be remixes.
	expect(t, do(t, req{method: "POST", path: "/v1/videos/uploads", as: &fan, idem: uuid.NewString(),
		body: map[string]any{"content_type": "text/plain", "size_bytes": 10, "remix": map[string]any{"video_id": src, "kind": "duet"}}}), 400)

	// Unknown, unpublished and not-for-everyone videos are unavailable.
	problem(start(&fan, map[string]any{"video_id": uuid.New(), "kind": "duet"}), 422, "remix-unavailable")
	draft := startUpload(t, &owner, 100)
	problem(start(&fan, map[string]any{"video_id": draft.VideoId, "kind": "duet"}), 422, "remix-unavailable")

	// The video's switch, then the creator's privacy settings.
	expect(t, do(t, req{method: "PATCH", path: "/v1/videos/" + src.String(), as: &owner, body: map[string]any{"allow_duet": false}}), 200)
	problem(start(&fan, map[string]any{"video_id": src, "kind": "duet"}), 422, "remix-not-allowed")
	expect(t, start(&owner, map[string]any{"video_id": src, "kind": "duet"}), 201) // own videos: always
	expect(t, do(t, req{method: "PATCH", path: "/v1/videos/" + src.String(), as: &owner, body: map[string]any{"allow_duet": true}}), 200)
	changeSettings(t, &owner, func(s *api.Settings) { s.Privacy.Stitch = "no_one"; s.Privacy.Duet = "friends" })
	problem(start(&fan, map[string]any{"video_id": src, "kind": "stitch"}), 422, "remix-not-allowed")
	problem(start(&fan, map[string]any{"video_id": src, "kind": "duet"}), 422, "remix-not-allowed")
	expect(t, do(t, req{method: "PUT", path: "/v1/users/" + owner.ID.String() + "/follow", as: &fan}), 204)
	expect(t, do(t, req{method: "PUT", path: "/v1/users/" + fan.ID.String() + "/follow", as: &owner}), 204)
	expect(t, start(&fan, map[string]any{"video_id": src, "kind": "duet"}), 201) // friends now

	// A block either way hides the video.
	changeSettings(t, &owner, func(s *api.Settings) { s.Privacy.Duet = "everyone" })
	expect(t, start(&other, map[string]any{"video_id": src, "kind": "duet"}), 201)
	expect(t, do(t, req{method: "PUT", path: "/v1/users/" + other.ID.String() + "/block", as: &owner}), 204)
	problem(start(&other, map[string]any{"video_id": src, "kind": "duet"}), 422, "remix-unavailable")
}
