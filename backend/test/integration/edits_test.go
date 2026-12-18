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

// Edit screen, photo and text posts (ADR 0046): the API stores the edit
// and hands it to the media worker in video.uploaded.
func TestEditsAndPostKinds(t *testing.T) {
	u := signedUp(t)
	edit := map[string]any{"speed": 2, "trim_start_ms": 500, "voice": "robot",
		"texts":    []map[string]any{{"text": "ሰላም", "x": 0.5, "y": 0.4, "color": "#C9F25D", "box": true}},
		"stickers": []map[string]any{{"kind": "wow", "x": 0.8, "y": 0.1}},
		"captions": []map[string]any{{"text": "hello", "start_ms": 0, "end_ms": 1500}}}
	start := func(body map[string]any) response {
		return do(t, req{method: "POST", path: "/v1/videos/uploads", as: &u, idem: uuid.NewString(), body: body})
	}
	for _, c := range []struct {
		ctype string
		size  int
		edit  map[string]any
	}{
		{"video/mp4", 4096, edit},
		{"image/jpeg", 50_000, map[string]any{"duration_ms": 8000}},
		{"text/plain", 120, map[string]any{"background": "lime"}},
	} {
		r := start(map[string]any{"content_type": c.ctype, "size_bytes": c.size, "edit": c.edit})
		expect(t, r, 201)
		var tk api.UploadTicket
		r.json(t, &tk)
		objects.put("videos/"+tk.VideoId.String()+"/original", int64(c.size))
		expect(t, do(t, req{method: "POST", path: fmt.Sprintf("/v1/videos/%s/complete", tk.VideoId), as: &u}), 202)
		var raw []byte
		if err := pool.QueryRow(context.Background(), `SELECT payload FROM platform.outbox
			WHERE subject = 'video.uploaded' AND payload->>'video_id' = $1`, tk.VideoId.String()).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		var p struct {
			ContentType string         `json:"content_type"`
			Edit        map[string]any `json:"edit"`
		}
		_ = json.Unmarshal(raw, &p)
		if p.ContentType != c.ctype || len(p.Edit) != len(c.edit) {
			t.Fatalf("%s: video.uploaded = %s", c.ctype, raw)
		}
	}
	// Limits: photos up to 20 MB, text up to 4 KB, schema-checked edits.
	for _, body := range []map[string]any{
		{"content_type": "image/png", "size_bytes": 21 << 20},
		{"content_type": "text/plain", "size_bytes": 5000},
	} {
		r := start(body)
		expect(t, r, 422)
		if p := r.problem(t); !strings.HasSuffix(p.Type, "upload-too-large") {
			t.Fatalf("problem = %+v", p)
		}
	}
	for _, bad := range []map[string]any{
		{"speed": 10}, {"voice": "alien"}, {"stickers": []map[string]any{{"kind": "nope", "x": 0, "y": 0}}},
		{"texts": []map[string]any{{"text": "x", "x": 2, "y": 0}}}, {"background": "plaid"},
	} {
		expect(t, start(map[string]any{"content_type": "video/mp4", "size_bytes": 10, "edit": bad}), 400)
	}
}
