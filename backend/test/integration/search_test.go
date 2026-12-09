package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/content"
	contentstore "github.com/benjipro-bayou/loop-media/backend/internal/content/store"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/users"
)

func withName(name string) userOpt {
	return func(c jwt.MapClaims) { c["name"] = name }
}

// word returns a lower-case word no other test uses.
func word() string {
	const letters = "abcdefghijklmnopqrstuvwxyz"
	b := []byte(uuid.NewString()[:12])
	for i, c := range b {
		b[i] = letters[int(c)%len(letters)]
	}
	return string(b)
}

func searchUsers(t *testing.T, as *user, q string) api.UserPage {
	t.Helper()
	r := do(t, req{method: "GET", path: "/v1/search/users?q=" + url.QueryEscape(q), as: as})
	expect(t, r, 200)
	var p api.UserPage
	r.json(t, &p)
	return p
}

func searchVideos(t *testing.T, as *user, query string) api.VideoPage {
	t.Helper()
	r := do(t, req{method: "GET", path: "/v1/search/videos?" + query, as: as})
	expect(t, r, 200)
	var p api.VideoPage
	r.json(t, &p)
	return p
}

func videoIDs(p api.VideoPage) map[uuid.UUID]bool {
	out := map[uuid.UUID]bool{}
	for _, v := range p.Items {
		out[v.Id] = true
	}
	return out
}

func TestSearchUsers(t *testing.T) {
	name := "Quokka " + word()
	found := signedUp(t, withName(name))
	viewer := signedUp(t)
	handle := "u" + found.ID.String()[:8]

	has := func(p api.UserPage) bool {
		for _, u := range p.Items {
			if u.Id == found.ID {
				return true
			}
		}
		return false
	}
	eventually(t, "user indexed by handle prefix", func() bool { return has(searchUsers(t, &viewer, "@"+handle[:7])) })
	if !has(searchUsers(t, &viewer, strings.ToUpper(name))) {
		t.Fatal("user not found by display name")
	}
	if has(searchUsers(t, &viewer, word())) {
		t.Fatal("unrelated query matched the user")
	}
}

func TestSearchVideos(t *testing.T) {
	creator, viewer := signedUp(t), signedUp(t)
	mod := signedUp(t, withRoles(authz.RoleModerator), withMFA(time.Minute))
	kw, tag := word(), word()

	upload := func(caption string) uuid.UUID {
		r := do(t, req{method: "POST", path: "/v1/videos/uploads", as: &creator, idem: uuid.NewString(),
			body: map[string]any{"content_type": "video/mp4", "size_bytes": 1000, "caption": caption}})
		expect(t, r, 201)
		var tk api.UploadTicket
		r.json(t, &tk)
		return tk.VideoId
	}
	base := time.Now()
	var ids []uuid.UUID
	for i := range 3 {
		id := upload("Morning " + kw + " walk #" + strings.ToUpper(tag))
		publish(t, id, base.Add(time.Duration(i)*time.Second))
		ids = append(ids, id)
	}
	hidden := upload("Draft " + kw) // never published, so never indexed or listed

	q := "q=" + url.QueryEscape(kw)
	eventually(t, "videos indexed", func() bool { return len(searchVideos(t, &viewer, q).Items) == 3 })
	all := videoIDs(searchVideos(t, &viewer, q))
	for _, id := range ids {
		if !all[id] {
			t.Fatalf("video %s missing", id)
		}
	}
	if all[hidden] {
		t.Fatal("unpublished video listed")
	}

	// Hashtags match case-insensitively; the newest comes first.
	byTag := searchVideos(t, &viewer, "q="+url.QueryEscape("#"+tag))
	if len(byTag.Items) != 3 || byTag.Items[0].Id != ids[2] {
		t.Fatalf("hashtag search = %+v", byTag.Items)
	}

	// Cursor paging returns every video once.
	first := searchVideos(t, &viewer, q+"&limit=2")
	if len(first.Items) != 2 || first.NextCursor == nil {
		t.Fatalf("first page = %d items, cursor %v", len(first.Items), first.NextCursor)
	}
	second := searchVideos(t, &viewer, q+"&limit=2&cursor="+url.QueryEscape(*first.NextCursor))
	if len(second.Items) != 1 || second.NextCursor != nil || videoIDs(first)[second.Items[0].Id] {
		t.Fatalf("second page = %+v", second)
	}

	// A removed video leaves the results.
	_, rep := report(t, &viewer, map[string]any{"target_type": "video", "target_id": ids[0], "reason": "Spam"})
	expect(t, do(t, req{method: "POST", path: "/v1/moderation/reports/" + rep.Id.String() + "/decision", as: &mod,
		idem: uuid.NewString(), body: map[string]any{"status": "action_taken", "note": "spam"}}), 200)
	if videoIDs(searchVideos(t, &viewer, q))[ids[0]] {
		t.Fatal("removed video still listed") // filtered at once, before the index catches up
	}
	eventually(t, "removed video dropped from the index", func() bool {
		r, err := http.Get(searchAddr + "/loop-videos-v1/_doc/" + ids[0].String())
		if err != nil {
			return false
		}
		defer r.Body.Close()
		var res struct{ Found bool }
		return r.StatusCode == 404 && json.NewDecoder(r.Body).Decode(&res) == nil && !res.Found
	})
}

func TestSearchValidation(t *testing.T) {
	u := signedUp(t)
	for _, path := range []string{"/v1/search/videos?q=%20%20", "/v1/search/videos", "/v1/search/users?q=" + strings.Repeat("a", 101)} {
		expect(t, do(t, req{method: "GET", path: path, as: &u}), 400)
	}
	expect(t, do(t, req{method: "GET", path: "/v1/search/users?q=x"}), 401)
}

// search-reindex brings in data that was never indexed (here: a video
// published without its event, as before search existed).
func TestSearchReindex(t *testing.T) {
	ctx := context.Background()
	creator, viewer := signedUp(t), signedUp(t)
	kw := word()
	r := do(t, req{method: "POST", path: "/v1/videos/uploads", as: &creator, idem: uuid.NewString(),
		body: map[string]any{"content_type": "video/mp4", "size_bytes": 1000, "caption": "Old " + kw}})
	expect(t, r, 201)
	var tk api.UploadTicket
	r.json(t, &tk)
	at := time.Now()
	if _, err := contentstore.New(pool).PublishVideo(ctx, contentstore.PublishVideoParams{ID: tk.VideoId, PublishedAt: &at}); err != nil {
		t.Fatal(err)
	}
	if n := len(searchVideos(t, &viewer, "q="+kw).Items); n != 0 {
		t.Fatalf("video found before reindex: %d", n)
	}
	before := outboxCount(t, "user.created", "user_id", creator.ID.String())
	nu, err := users.ReplayCreated(ctx, pool)
	if err != nil || nu < 2 {
		t.Fatalf("ReplayCreated = %d, %v", nu, err)
	}
	if after := outboxCount(t, "user.created", "user_id", creator.ID.String()); after != before+1 {
		t.Fatalf("user.created rows %d -> %d", before, after)
	}
	if nv, err := content.ReplayPublished(ctx, pool); err != nil || nv < 1 {
		t.Fatalf("ReplayPublished = %d, %v", nv, err)
	}
	eventually(t, "reindexed video", func() bool { return len(searchVideos(t, &viewer, "q="+kw).Items) == 1 })
}
