package integration

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/erasure"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
)

// Closing an account and downloading its data (ADR 0066).

var closures *erasure.Service

// fakeSignIns records which sign-in accounts were deleted.
type fakeSignIns struct {
	mu      sync.Mutex
	deleted []uuid.UUID
}

var signIns = &fakeSignIns{}

func (f *fakeSignIns) DeleteUser(_ context.Context, id uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleted = append(f.deleted, id)
	return nil
}

func (f *fakeSignIns) has(id uuid.UUID) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Contains(f.deleted, id)
}

func closeAccount(as *user, kind string) req {
	return req{method: "PUT", path: "/v1/users/me/closure", as: as, body: map[string]any{"kind": kind}}
}

func count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestDeactivateAccount(t *testing.T) {
	a, b, mod := signedUp(t), signedUp(t), moderatorUser(t)
	mine, theirs := publishedVideo(t, &a), publishedVideo(t, &b)
	expect(t, do(t, req{method: "POST", path: "/v1/videos/" + theirs.String() + "/comments", as: &a, idem: uuid.NewString(), body: map[string]any{"body": "hello from a"}}), 201)
	expect(t, do(t, req{method: "PUT", path: "/v1/users/" + b.ID.String() + "/follow", as: &a}), 204)
	person := "/v1/users/" + a.ID.String()

	expect(t, do(t, closeAccount(&a, "forever")), 400)
	first := call[api.AccountClosure](t, closeAccount(&a, "deactivated"), 200)
	if again := call[api.AccountClosure](t, closeAccount(&a, "deactivated"), 200); first.EraseAt != nil || !again.RequestedAt.Equal(first.RequestedAt) {
		t.Fatalf("closure = %+v, then %+v", first, again)
	}
	// Only the way back is open to a.
	if me := call[api.User](t, req{method: "GET", path: "/v1/users/me", as: &a}, 200); me.Closure == nil || me.Closure.Kind != "deactivated" {
		t.Fatalf("me.closure = %+v", me.Closure)
	}
	expectProblem(t, do(t, req{method: "GET", path: "/v1/feed", as: &a}), 403, "account-closed")
	// Nobody else finds a; a moderator still does.
	for _, path := range []string{person, person + "/videos", "/v1/videos/" + mine.String()} {
		expect(t, do(t, req{method: "GET", path: path, as: &b}), 404)
	}
	expect(t, do(t, req{method: "PUT", path: person + "/follow", as: &b}), 404)
	expect(t, do(t, req{method: "GET", path: person, as: &mod}), 200)
	if c := commentsOf(t, &b, theirs, ""); len(c.Items) != 0 {
		t.Fatalf("comments of a closed account: %+v", c.Items)
	}
	if f := call[api.UserPage](t, req{method: "GET", path: "/v1/users/" + b.ID.String() + "/followers", as: &b}, 200); slices.Contains(listedUsers(f), a.ID) {
		t.Fatal("closed account still listed as a follower")
	}
	// Never erased, however long it takes.
	if _, err := closures.Run(t.Context(), time.Now().AddDate(2, 0, 0)); err != nil || signIns.has(a.ID) {
		t.Fatalf("a deactivated account was erased (%v)", err)
	}

	back := req{method: "DELETE", path: "/v1/users/me/closure", as: &a}
	expect(t, do(t, back), 204)
	expect(t, do(t, back), 204)
	if me := call[api.User](t, req{method: "GET", path: "/v1/users/me", as: &a}, 200); me.Closure != nil {
		t.Fatalf("closure after coming back = %+v", me.Closure)
	}
	expect(t, do(t, req{method: "GET", path: "/v1/videos/" + mine.String(), as: &b}), 200)
	if c := commentsOf(t, &b, theirs, ""); len(c.Items) != 1 {
		t.Fatalf("comments after coming back: %+v", c.Items)
	}
}

func TestDeleteAccount(t *testing.T) {
	a, b := signedUp(t), signedUp(t)
	mine, theirs := publishedVideo(t, &a), publishedVideo(t, &b)
	comment := call[api.Comment](t, req{method: "POST", path: "/v1/videos/" + theirs.String() + "/comments", as: &b, idem: uuid.NewString(), body: map[string]any{"body": "mine stays"}}, 201)
	expect(t, do(t, req{method: "POST", path: "/v1/videos/" + theirs.String() + "/comments", as: &a, idem: uuid.NewString(), body: map[string]any{"body": "mine goes"}}), 201)
	expect(t, do(t, req{method: "PUT", path: "/v1/comments/" + comment.Id.String() + "/like", as: &a}), 204)
	expect(t, do(t, req{method: "PUT", path: "/v1/users/me/photo", as: &a, raw: pngPhoto(t), headers: map[string]string{"Content-Type": "image/png"}}), 200)
	conv := call[api.Conversation](t, req{method: "POST", path: "/v1/conversations", as: &a, idem: uuid.NewString(), body: map[string]any{"user_id": b.ID}}, 200)
	say := func(as *user) response {
		return do(t, req{method: "POST", path: "/v1/conversations/" + conv.Id.String() + "/messages", as: as, idem: uuid.NewString(), body: map[string]any{"body": "hi"}})
	}
	expect(t, say(&a), 201)
	expect(t, say(&b), 201)
	handle := profile(t, &b, a.ID).Handle

	c := call[api.AccountClosure](t, closeAccount(&a, "deletion"), 200)
	if c.EraseAt == nil || c.EraseAt.Sub(c.RequestedAt).Round(time.Hour) != 30*24*time.Hour {
		t.Fatalf("erase_at = %v, requested %v", c.EraseAt, c.RequestedAt)
	}
	expectProblem(t, say(&b), 422, "account-unavailable")
	// The data can still be taken along, and is there until day 30.
	if d := call[map[string]any](t, req{method: "GET", path: "/v1/users/me/export", as: &a}, 200); d["account"] == nil {
		t.Fatalf("export = %v", d)
	}
	if _, err := closures.Run(t.Context(), time.Now().AddDate(0, 0, 29)); err != nil || signIns.has(a.ID) {
		t.Fatalf("erased early (%v)", err)
	}

	// Evidence of a child-safety case waits for the case.
	if _, err := pool.Exec(t.Context(), `INSERT INTO moderation.safety_cases (id, video_id, creator_id, source, kind, distance, frame_ms) VALUES ($1, $2, $3, 'test', 'md5', 0, 0)`, uuid.New(), mine, a.ID); err != nil {
		t.Fatal(err)
	}
	day31 := time.Now().AddDate(0, 0, 31)
	if _, err := closures.Run(t.Context(), day31); err != nil || signIns.has(a.ID) {
		t.Fatalf("erased despite an open safety case (%v)", err)
	}
	if _, err := pool.Exec(t.Context(), `UPDATE moderation.safety_cases SET status = 'dismissed', note = 'false match', decided_by = $1, decided_at = now() WHERE creator_id = $1`, a.ID); err != nil {
		t.Fatal(err)
	}
	if n, err := closures.Run(t.Context(), day31.AddDate(0, 0, 2)); err != nil || n < 1 || !signIns.has(a.ID) {
		t.Fatalf("erased %d (%v)", n, err)
	}

	for name, sql := range map[string]string{
		"comments":      `SELECT count(*) FROM social.comments WHERE author_id = $1`,
		"comment likes": `SELECT count(*) FROM social.comment_likes WHERE user_id = $1`,
		"messages":      `SELECT count(*) FROM messages.messages WHERE sender_id = $1`,
		"settings":      `SELECT count(*) FROM users.settings WHERE user_id = $1`,
		"video files":   `SELECT count(*) FROM content.videos WHERE creator_id = $1 AND purged_at IS NULL`,
	} {
		if n := count(t, sql, a.ID); n != 0 {
			t.Errorf("%s left: %d", name, n)
		}
	}
	if n := count(t, `SELECT likes_count FROM social.comments WHERE id = $1`, comment.Id); n != 0 {
		t.Errorf("b's comment still has %d likes", n)
	}
	if n := count(t, `SELECT count(*) FROM platform.outbox WHERE subject = 'video.removed' AND payload->'payload'->>'video_id' = $1 OR subject = 'video.removed' AND payload->>'video_id' = $1`, mine.String()); n != 1 {
		t.Errorf("video.removed events = %d, want 1", n)
	}
	var left string
	if err := pool.QueryRow(t.Context(), `SELECT handle || ' ' || display_name || ' ' || coalesce(photo::text, '') FROM users.users WHERE id = $1`, a.ID).Scan(&left); err != nil || strings.Contains(left, handle) || !strings.HasSuffix(left, " Deleted account ") {
		t.Errorf("profile left = %q, %v", left, err)
	}
	// b keeps their side, and a token still valid cannot bring a back.
	if m := call[api.MessagePage](t, req{method: "GET", path: "/v1/conversations/" + conv.Id.String() + "/messages", as: &b}, 200); len(m.Items) != 1 {
		t.Errorf("b's messages = %+v", m.Items)
	}
	expect(t, do(t, req{method: "DELETE", path: "/v1/users/me/closure", as: &a}), 204)
	expectProblem(t, do(t, req{method: "GET", path: "/v1/feed", as: &a}), 403, "account-closed")
	expect(t, do(t, closeAccount(&a, "deactivated")), 404)
}

func TestCloseAccountRefused(t *testing.T) {
	staff := newUser(t, withRoles(authz.RoleSupport))
	call[api.User](t, req{method: "GET", path: "/v1/users/me", as: &staff}, 200)
	expectProblem(t, do(t, closeAccount(&staff, "deletion")), 422, "staff-account")

	live := signedUp(t)
	if _, err := pool.Exec(t.Context(), `INSERT INTO live.streams (id, creator_id, title, status, key_hash, started_at) VALUES ($1, $2, 'On air', 'live', sha256($3), now())`, uuid.New(), live.ID, live.ID[:]); err != nil {
		t.Fatal(err)
	}
	expectProblem(t, do(t, closeAccount(&live, "deactivated")), 422, "live-running")
	expect(t, do(t, req{method: "GET", path: "/v1/users/me/export"}), 401)
}

func TestClosedSellerIsOffSale(t *testing.T) {
	mod, buyer := moderatorUser(t), signedUp(t)
	seller := approvedSeller(t, &mod)
	p := liveProduct(t, &seller, &mod, "Leather belt", 5)
	path := "/v1/shop/products/" + p.Id.String()
	expect(t, do(t, req{method: "GET", path: path, as: &buyer}), 200)
	call[api.AccountClosure](t, closeAccount(&seller, "deactivated"), 200)
	expect(t, do(t, req{method: "GET", path: path, as: &buyer}), 404)
	expect(t, do(t, req{method: "DELETE", path: "/v1/users/me/closure", as: &seller}), 204)
	expect(t, do(t, req{method: "GET", path: path, as: &buyer}), 200)

	// An order under way keeps both accounts open.
	addToCart(t, &buyer, p.Id, 1)
	checkout(t, &buyer, &seller)
	expectProblem(t, do(t, closeAccount(&buyer, "deletion")), 422, "open-orders")
	expectProblem(t, do(t, closeAccount(&seller, "deletion")), 422, "open-orders")
}

func TestExportHoldsWhatIsMine(t *testing.T) {
	a, b := signedUp(t), signedUp(t)
	theirs := publishedVideo(t, &b)
	expect(t, do(t, req{method: "POST", path: "/v1/videos/" + theirs.String() + "/comments", as: &a, idem: uuid.NewString(), body: map[string]any{"body": "words of a"}}), 201)
	expect(t, do(t, req{method: "POST", path: "/v1/videos/" + theirs.String() + "/comments", as: &b, idem: uuid.NewString(), body: map[string]any{"body": "words of b"}}), 201)
	r := do(t, req{method: "GET", path: "/v1/users/me/export", as: &a})
	expect(t, r, 200)
	var d map[string]json.RawMessage
	if err := json.Unmarshal(r.Body, &d); err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"account", "posts", "activity", "messages", "live", "watch_history", "coins", "shop", "support", "safety"} {
		if len(d[part]) < 2 {
			t.Errorf("part %s missing: %s", part, d[part])
		}
	}
	if s := string(d["activity"]); !strings.Contains(s, "words of a") || strings.Contains(s, "words of b") {
		t.Errorf("activity = %s", s)
	}
}
