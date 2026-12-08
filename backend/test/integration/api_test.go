package integration

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	contentstore "github.com/benjipro-bayou/loop-media/backend/internal/content/store"
)

func TestHealthEndpointsArePublic(t *testing.T) {
	expect(t, do(t, req{method: "GET", path: "/healthz"}), 204)
	expect(t, do(t, req{method: "GET", path: "/readyz"}), 204)
}

func TestAuthenticationRequiredOnEveryV1Route(t *testing.T) {
	for _, path := range []string{"/v1/users/me", "/v1/feed", "/v1/admin/connectors"} {
		r := do(t, req{method: "GET", path: path})
		expect(t, r, 401)
		if p := r.problem(t); p.Instance == "" || r.Header.Get("X-Request-ID") != p.Instance {
			t.Fatalf("%s: problem instance %q vs request id %q", path, p.Instance, r.Header.Get("X-Request-ID"))
		}
	}
	bad := user{token: "eyJhbGciOiJub25lIn0.eyJzdWIiOiJ4In0."}
	expect(t, do(t, req{method: "GET", path: "/v1/users/me", as: &bad}), 401)
}

func TestCurrentUserIsCreatedOnFirstCall(t *testing.T) {
	u := newUser(t)
	r := do(t, req{method: "GET", path: "/v1/users/me", as: &u})
	expect(t, r, 200)
	var got api.User
	r.json(t, &got)
	if got.Id != u.ID || got.Handle == "" || got.DisplayName != "Test User" {
		t.Fatalf("user = %+v", got)
	}
	again := do(t, req{method: "GET", path: "/v1/users/me", as: &u})
	var got2 api.User
	again.json(t, &got2)
	if got2.CreatedAt != got.CreatedAt {
		t.Fatal("second call created a new profile")
	}
}

func startUpload(t *testing.T, u *user, size int64) api.UploadTicket {
	t.Helper()
	r := do(t, req{method: "POST", path: "/v1/videos/uploads", as: u, idem: uuid.NewString(),
		body: map[string]any{"content_type": "video/mp4", "size_bytes": size, "caption": "hello"}})
	expect(t, r, 201)
	var tk api.UploadTicket
	r.json(t, &tk)
	return tk
}

func TestUploadFlow(t *testing.T) {
	creator := newUser(t)
	other := newUser(t)

	t.Run("idempotency replays the first result and rejects a changed body", func(t *testing.T) {
		key := uuid.NewString()
		body := map[string]any{"content_type": "video/mp4", "size_bytes": 1000}
		first := do(t, req{method: "POST", path: "/v1/videos/uploads", as: &creator, idem: key, body: body})
		expect(t, first, 201)
		second := do(t, req{method: "POST", path: "/v1/videos/uploads", as: &creator, idem: key, body: body})
		expect(t, second, 201)
		if string(first.Body) != string(second.Body) || second.Header.Get("Idempotent-Replayed") != "true" {
			t.Fatalf("replay differs:\n%s\n%s", first.Body, second.Body)
		}
		body["size_bytes"] = 2000
		changed := do(t, req{method: "POST", path: "/v1/videos/uploads", as: &creator, idem: key, body: body})
		expect(t, changed, 422)
		// The same key from another user is a different request.
		expect(t, do(t, req{method: "POST", path: "/v1/videos/uploads", as: &other, idem: key, body: body}), 201)
	})

	t.Run("input is validated", func(t *testing.T) {
		expect(t, do(t, req{method: "POST", path: "/v1/videos/uploads", as: &creator,
			body: map[string]any{"content_type": "video/mp4", "size_bytes": 10}}), 400) // no Idempotency-Key
		expect(t, do(t, req{method: "POST", path: "/v1/videos/uploads", as: &creator, idem: uuid.NewString(),
			body: map[string]any{"content_type": "application/x-msdownload", "size_bytes": 10}}), 400)
		expect(t, do(t, req{method: "POST", path: "/v1/videos/uploads", as: &creator, idem: uuid.NewString(),
			body: map[string]any{"content_type": "video/mp4", "size_bytes": 10, "extra": true}}), 400)
		expect(t, do(t, req{method: "POST", path: "/v1/videos/uploads", as: &creator, idem: uuid.NewString(),
			body: map[string]any{"content_type": "video/mp4", "size_bytes": int64(1) << 40}}), 400) // over the limit
		r := do(t, req{method: "POST", path: "/v1/videos/uploads", as: &creator, idem: uuid.NewString(),
			body: map[string]any{"content_type": "video/mp4", "size_bytes": 10}, headers: map[string]string{"Content-Type": "text/plain"}})
		expect(t, r, 415)
	})

	t.Run("complete checks the object and emits one event", func(t *testing.T) {
		tk := startUpload(t, &creator, 4096)
		path := fmt.Sprintf("/v1/videos/%s/complete", tk.VideoId)
		expect(t, do(t, req{method: "POST", path: path, as: &creator}), 409) // not uploaded yet
		key := "videos/" + tk.VideoId.String() + "/original"
		objects.put(key, 10)
		expect(t, do(t, req{method: "POST", path: path, as: &creator}), 409) // size mismatch
		objects.put(key, 4096)
		expect(t, do(t, req{method: "POST", path: path, as: &other}), 404) // not theirs
		r := do(t, req{method: "POST", path: path, as: &creator})
		expect(t, r, 202)
		var v api.Video
		r.json(t, &v)
		if v.State != api.Uploaded {
			t.Fatalf("state %s", v.State)
		}
		expect(t, do(t, req{method: "POST", path: path, as: &creator}), 202)
		if n := outboxCount(t, "video.uploaded", "video_id", tk.VideoId.String()); n != 1 {
			t.Fatalf("video.uploaded events = %d, want 1", n)
		}
		// Unpublished videos are visible only to their creator.
		expect(t, do(t, req{method: "GET", path: "/v1/videos/" + tk.VideoId.String(), as: &creator}), 200)
		expect(t, do(t, req{method: "GET", path: "/v1/videos/" + tk.VideoId.String(), as: &other}), 404)
	})
}

// publish moves a video straight to published, standing in for the
// media pipeline and moderation gate that come in later sprints.
func publish(t *testing.T, id uuid.UUID, at time.Time) {
	t.Helper()
	if _, err := contentstore.New(pool).PublishVideo(context.Background(), contentstore.PublishVideoParams{ID: id, PublishedAt: &at}); err != nil {
		t.Fatal(err)
	}
}

func TestFeedCursorPagination(t *testing.T) {
	creator := newUser(t)
	viewer := newUser(t)
	base := time.Now().Add(time.Hour) // newer than other tests' videos
	want := map[uuid.UUID]bool{}
	for i := range 7 {
		tk := startUpload(t, &creator, 100)
		publish(t, tk.VideoId, base.Add(time.Duration(i)*time.Second))
		want[tk.VideoId] = true
	}
	seen := map[uuid.UUID]bool{}
	cursor := ""
	var prev *time.Time
	for pages := 0; pages < 10; pages++ {
		path := "/v1/feed?limit=3"
		if cursor != "" {
			path += "&cursor=" + cursor
		}
		r := do(t, req{method: "GET", path: path, as: &viewer})
		expect(t, r, 200)
		var page api.VideoPage
		r.json(t, &page)
		if len(page.Items) > 3 {
			t.Fatalf("page has %d items", len(page.Items))
		}
		for _, v := range page.Items {
			if seen[v.Id] {
				t.Fatalf("video %s repeated", v.Id)
			}
			seen[v.Id] = true
			if prev != nil && v.PublishedAt.After(*prev) {
				t.Fatal("feed not newest first")
			}
			prev = v.PublishedAt
		}
		if page.NextCursor == nil {
			break
		}
		cursor = *page.NextCursor
	}
	for id := range want {
		if !seen[id] {
			t.Fatalf("video %s missing from feed", id)
		}
	}
	expect(t, do(t, req{method: "GET", path: "/v1/feed?limit=101", as: &viewer}), 400)
	expect(t, do(t, req{method: "GET", path: "/v1/feed?cursor=bm9wZQ", as: &viewer}), 400)
}

func TestComments(t *testing.T) {
	creator := newUser(t)
	fan := newUser(t)
	tk := startUpload(t, &creator, 100)
	path := "/v1/videos/" + tk.VideoId.String() + "/comments"

	expect(t, do(t, req{method: "POST", path: path, as: &creator, idem: uuid.NewString(), body: map[string]any{"body": "too early"}}), 409)
	publish(t, tk.VideoId, time.Now())

	expect(t, do(t, req{method: "POST", path: path, as: &fan, idem: uuid.NewString(), body: map[string]any{"body": ""}}), 400)
	expect(t, do(t, req{method: "POST", path: path, as: &fan, idem: uuid.NewString(), body: map[string]any{"body": strings.Repeat("x", 2001)}}), 400)
	for i := range 5 {
		expect(t, do(t, req{method: "POST", path: path, as: &fan, idem: uuid.NewString(), body: map[string]any{"body": fmt.Sprintf("c%d", i)}}), 201)
	}
	if n := outboxCount(t, "comment.created", "video_id", tk.VideoId.String()); n != 5 {
		t.Fatalf("comment.created events = %d", n)
	}
	var bodies []string
	cursor := ""
	for {
		p := path + "?limit=2"
		if cursor != "" {
			p += "&cursor=" + cursor
		}
		r := do(t, req{method: "GET", path: p, as: &creator})
		expect(t, r, 200)
		var page api.CommentPage
		r.json(t, &page)
		for _, c := range page.Items {
			bodies = append(bodies, c.Body)
		}
		if page.NextCursor == nil {
			break
		}
		cursor = *page.NextCursor
	}
	if strings.Join(bodies, ",") != "c0,c1,c2,c3,c4" {
		t.Fatalf("comments = %v", bodies)
	}
	expect(t, do(t, req{method: "GET", path: "/v1/videos/" + uuid.NewString() + "/comments", as: &fan}), 404)
}

func TestCreateEndpointsRejectNonJSON(t *testing.T) {
	u := newUser(t)
	r, err := http.NewRequest("POST", server.URL+"/v1/videos/uploads", strings.NewReader("content_type=video/mp4"))
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Authorization", "Bearer "+u.token)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Idempotency-Key", uuid.NewString())
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 415 {
		t.Fatalf("status %d", resp.StatusCode)
	}
}
