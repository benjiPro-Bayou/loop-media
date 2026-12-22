package integration

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/social"
)

// ages is what the fake directory says about people's ages: 30 unless a
// test sets something else; -1 means no date of birth.
var ages sync.Map

func testAge(_ context.Context, id uuid.UUID) (int, bool, error) {
	if v, ok := ages.Load(id); ok {
		return v.(int), v.(int) >= 0, nil
	}
	return 30, true, nil
}

func commentCall[T any](t *testing.T, rq req, status int) T {
	t.Helper()
	r := do(t, rq)
	expect(t, r, status)
	var out T
	r.json(t, &out)
	return out
}

func postComment(t *testing.T, as *user, video uuid.UUID, body string, parent *uuid.UUID) api.Comment {
	t.Helper()
	b := map[string]any{"body": body}
	if parent != nil {
		b["parent_id"] = parent
	}
	return commentCall[api.Comment](t, req{method: "POST", path: "/v1/videos/" + video.String() + "/comments", as: as, idem: uuid.NewString(), body: b}, 201)
}

func commentsOf(t *testing.T, as *user, video uuid.UUID, query string) api.CommentPage {
	t.Helper()
	return commentCall[api.CommentPage](t, req{method: "GET", path: "/v1/videos/" + video.String() + "/comments" + query, as: as}, 200)
}

func bodies(p api.CommentPage) []string {
	out := make([]string, len(p.Items))
	for i, c := range p.Items {
		out[i] = c.Body
	}
	return out
}

func path(c api.Comment, rest string) string { return "/v1/comments/" + c.Id.String() + rest }

// hasNotification waits for a notification of kind about comment.
func hasNotification(t *testing.T, u *user, kind string, comment uuid.UUID) api.Notification {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(300 * time.Millisecond) {
		for _, n := range notificationsOf(t, u).Items {
			if string(n.Kind) == kind && n.CommentId != nil && *n.CommentId == comment {
				return n
			}
		}
	}
	t.Fatalf("no %s notification for comment %s", kind, comment)
	return api.Notification{}
}

func TestEditComment(t *testing.T) {
	creator, author, other := signedUp(t), signedUp(t), signedUp(t)
	video := publishedVideo(t, &creator)
	c := postComment(t, &author, video, "helo", nil)
	if c.EditedAt != nil {
		t.Fatalf("new comment is marked edited: %+v", c)
	}
	edit := func(as *user, body string) response {
		return do(t, req{method: "PATCH", path: path(c, ""), as: as, body: map[string]any{"body": body}})
	}
	// The creator of the video can delete it but never put words in
	// someone's mouth.
	expect(t, edit(&other, "x"), 403)
	expect(t, edit(&creator, "x"), 403)
	expect(t, edit(&author, "   "), 400)

	// The same text is not an edit.
	r := edit(&author, "helo")
	expect(t, r, 200)
	var got api.Comment
	r.json(t, &got)
	if got.EditedAt != nil {
		t.Fatal("unchanged text marked the comment edited")
	}
	r = edit(&author, " hello ")
	expect(t, r, 200)
	r.json(t, &got)
	if got.Body != "hello" || got.EditedAt == nil {
		t.Fatalf("edited = %+v", got)
	}
	if l := commentsOf(t, &other, video, ""); l.Items[0].Body != "hello" || l.Items[0].EditedAt == nil {
		t.Fatalf("list = %+v", l.Items)
	}
	expect(t, do(t, req{method: "PATCH", path: "/v1/comments/" + uuid.NewString(), as: &author, body: map[string]any{"body": "x"}}), 404)
}

func TestDeleteCommentTakesRepliesAndCounts(t *testing.T) {
	creator, author, other := signedUp(t), signedUp(t), signedUp(t)
	video := publishedVideo(t, &creator)
	c := postComment(t, &author, video, "first", nil)
	reply := postComment(t, &other, video, "a reply", &c.Id)
	mine := postComment(t, &other, video, "second", nil)
	count := func() int64 {
		return commentCall[api.VideoStats](t, req{method: "GET", path: "/v1/videos/" + video.String() + "/stats", as: &creator}, 200).CommentsCount
	}
	if n := count(); n != 3 {
		t.Fatalf("count = %d, want 3", n)
	}
	del := func(as *user, c api.Comment) response { return do(t, req{method: "DELETE", path: path(c, ""), as: as}) }
	expect(t, del(&other, c), 403)
	expect(t, del(&author, c), 204)
	expect(t, del(&author, c), 404)
	expect(t, do(t, req{method: "GET", path: path(reply, ""), as: &other}), 404)
	if n := count(); n != 1 {
		t.Fatalf("count after delete = %d, want 1", n)
	}
	// The video's creator clears comments on their own video.
	expect(t, del(&creator, mine), 204)
	if l := commentsOf(t, &other, video, ""); len(l.Items) != 0 {
		t.Fatalf("list = %+v", l.Items)
	}
	// Retention: nothing goes early, then the rows go.
	if _, err := social.PurgeComments(t.Context(), pool, time.Now()); err != nil {
		t.Fatal(err)
	}
	left := func() (n int) {
		if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM social.comments WHERE video_id = $1`, video).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := left(); n != 3 {
		t.Fatalf("rows kept = %d, want 3", n)
	}
	// Only this test's rows are due: other tests share the database.
	if _, err := pool.Exec(t.Context(), `UPDATE social.comments SET deleted_at = now() - interval '31 days' WHERE video_id = $1`, video); err != nil {
		t.Fatal(err)
	}
	if _, err := social.PurgeComments(t.Context(), pool, time.Now()); err != nil {
		t.Fatal(err)
	}
	if n := left(); n != 0 {
		t.Fatalf("rows after purge = %d", n)
	}
}

func TestRepliesAndNotifications(t *testing.T) {
	creator, author, replier := signedUp(t), signedUp(t), signedUp(t)
	video, elsewhere := publishedVideo(t, &creator), publishedVideo(t, &creator)
	c := postComment(t, &author, video, "what lens is this?", nil)
	r1 := postComment(t, &replier, video, "a 35mm", &c.Id)
	// A reply to a reply joins the same top comment.
	r2 := postComment(t, &author, video, "thanks!", &r1.Id)
	if r1.ParentId == nil || *r1.ParentId != c.Id || r2.ParentId == nil || *r2.ParentId != c.Id {
		t.Fatalf("parents = %v %v, want %s", r1.ParentId, r2.ParentId, c.Id)
	}
	// Replies are not in the main list, only counted on their comment.
	l := commentsOf(t, &replier, video, "")
	if len(l.Items) != 1 || l.Items[0].RepliesCount != 2 {
		t.Fatalf("list = %+v", l.Items)
	}
	p1 := commentCall[api.CommentPage](t, req{method: "GET", path: path(c, "/replies?limit=1"), as: &replier}, 200)
	if len(p1.Items) != 1 || p1.Items[0].Id != r1.Id || p1.NextCursor == nil {
		t.Fatalf("replies page 1 = %+v", p1)
	}
	p2 := commentCall[api.CommentPage](t, req{method: "GET", path: path(c, "/replies?limit=1&cursor="+*p1.NextCursor), as: &replier}, 200)
	if len(p2.Items) != 1 || p2.Items[0].Id != r2.Id || p2.NextCursor != nil {
		t.Fatalf("replies page 2 = %+v", p2)
	}
	hasNotification(t, &author, "comment_reply", r1.Id)
	hasNotification(t, &replier, "comment_reply", r2.Id)

	// A parent on another video, or an unknown one, is refused.
	expect(t, do(t, req{method: "POST", path: "/v1/videos/" + elsewhere.String() + "/comments", as: &replier, idem: uuid.NewString(),
		body: map[string]any{"body": "x", "parent_id": c.Id}}), 400)
	expect(t, do(t, req{method: "POST", path: "/v1/videos/" + video.String() + "/comments", as: &replier, idem: uuid.NewString(),
		body: map[string]any{"body": "x", "parent_id": uuid.New()}}), 400)
}

func TestTopCommentsLikesAndPin(t *testing.T) {
	creator, a, b := signedUp(t), signedUp(t), signedUp(t)
	video := publishedVideo(t, &creator)
	one := postComment(t, &a, video, "one", nil)
	two := postComment(t, &a, video, "two", nil)
	three := postComment(t, &a, video, "three", nil)
	like := func(as *user, c api.Comment, method string) {
		t.Helper()
		expect(t, do(t, req{method: method, path: path(c, "/like"), as: as}), 204)
	}
	like(&a, one, "PUT")
	like(&b, one, "PUT")
	like(&b, one, "PUT") // repeating counts once
	like(&b, two, "PUT")
	like(&b, three, "PUT")
	like(&b, three, "DELETE")
	like(&b, three, "DELETE")

	top := commentsOf(t, &b, video, "?sort=top")
	if got := bodies(top); !slices.Equal(got, []string{"one", "two", "three"}) {
		t.Fatalf("top = %v", got)
	}
	if c := top.Items[0]; c.LikesCount != 2 || !c.Liked || top.Items[2].LikesCount != 0 || top.Items[2].Liked {
		t.Fatalf("likes = %+v", top.Items)
	}
	if got := bodies(commentsOf(t, &b, video, "")); !slices.Equal(got, []string{"one", "two", "three"}) {
		t.Fatalf("oldest = %v", got)
	}

	// Pinned leads the first page only; paging never repeats it.
	expect(t, do(t, req{method: "PUT", path: path(three, "/pin"), as: &a}), 403)
	expect(t, do(t, req{method: "PUT", path: path(two, "/pin"), as: &creator}), 204)
	expect(t, do(t, req{method: "PUT", path: path(three, "/pin"), as: &creator}), 204) // replaces
	p1 := commentsOf(t, &b, video, "?sort=top&limit=1")
	if got := bodies(p1); !slices.Equal(got, []string{"three", "one"}) || !p1.Items[0].Pinned || p1.NextCursor == nil {
		t.Fatalf("page 1 = %v %+v", got, p1)
	}
	p2 := commentsOf(t, &b, video, "?sort=top&limit=1&cursor="+*p1.NextCursor)
	if got := bodies(p2); !slices.Equal(got, []string{"two"}) || p2.NextCursor != nil || p2.Items[0].Pinned {
		t.Fatalf("page 2 = %v", got)
	}
	reply := postComment(t, &b, video, "reply", &one.Id)
	expect(t, do(t, req{method: "PUT", path: path(reply, "/pin"), as: &creator}), 422)
	expect(t, do(t, req{method: "DELETE", path: path(three, "/pin"), as: &creator}), 204)
	if got := bodies(commentsOf(t, &b, video, "?sort=top")); !slices.Equal(got, []string{"one", "two", "three"}) {
		t.Fatalf("unpinned = %v", got)
	}
	expect(t, do(t, req{method: "GET", path: "/v1/videos/" + video.String() + "/comments?sort=best", as: &b}), 400)
}

func TestBlockedPeopleAndComments(t *testing.T) {
	creator, a, b := signedUp(t), signedUp(t), signedUp(t)
	video := publishedVideo(t, &creator)
	c := postComment(t, &a, video, "from a", nil)
	postComment(t, &creator, video, "from the creator", nil)
	expect(t, do(t, req{method: "PUT", path: "/v1/users/" + a.ID.String() + "/block", as: &b}), 204)
	for _, sort := range []string{"", "?sort=top"} {
		if got := bodies(commentsOf(t, &b, video, sort)); !slices.Equal(got, []string{"from the creator"}) {
			t.Fatalf("%q: blocked author still listed: %v", sort, got)
		}
	}
	expect(t, do(t, req{method: "PUT", path: path(c, "/like"), as: &b}), 403)
	expect(t, do(t, req{method: "POST", path: "/v1/videos/" + video.String() + "/comments", as: &b, idem: uuid.NewString(),
		body: map[string]any{"body": "x", "parent_id": c.Id}}), 403)
	// Someone the creator blocked cannot comment.
	expect(t, do(t, req{method: "PUT", path: "/v1/users/" + b.ID.String() + "/block", as: &creator}), 204)
	expect(t, do(t, req{method: "POST", path: "/v1/videos/" + video.String() + "/comments", as: &b, idem: uuid.NewString(),
		body: map[string]any{"body": "x"}}), 403)
}

func TestModeratorsReviewComments(t *testing.T) {
	creator, author, reporter := signedUp(t), signedUp(t), signedUp(t)
	mod := newUser(t, withRoles(authz.RoleModerator), withMFA(time.Minute))
	video := publishedVideo(t, &creator)
	c := postComment(t, &author, video, "something unkind", nil)
	rep := commentCall[api.Report](t, req{method: "POST", path: "/v1/reports", as: &reporter, idem: uuid.NewString(),
		body: map[string]any{"target_type": "comment", "target_id": c.Id, "reason": "Harassment or bullying"}}, 201)
	// Editing after the report does not hide what was said.
	expect(t, do(t, req{method: "PATCH", path: path(c, ""), as: &author, body: map[string]any{"body": "something kind"}}), 200)
	review := "/v1/moderation/comments/" + c.Id.String()
	expect(t, do(t, req{method: "GET", path: review, as: &creator}), 403)
	got := commentCall[api.ReviewComment](t, req{method: "GET", path: review, as: &mod}, 200)
	if got.Body != "something kind" || len(got.Earlier) != 1 || got.Earlier[0].Body != "something unkind" || got.DeletedAt != nil {
		t.Fatalf("review = %+v", got)
	}
	expect(t, do(t, req{method: "POST", path: "/v1/moderation/reports/" + rep.Id.String() + "/decision", as: &mod, idem: uuid.NewString(),
		body: map[string]any{"status": "action_taken"}}), 200)
	expect(t, do(t, req{method: "GET", path: path(c, ""), as: &author}), 404)
	if got = commentCall[api.ReviewComment](t, req{method: "GET", path: review, as: &mod}, 200); got.DeletedAt == nil {
		t.Fatal("action taken did not remove the comment")
	}
}

func TestGiftForAComment(t *testing.T) {
	creator, best, teen, unknown := signedUp(t), signedUp(t), signedUp(t), signedUp(t)
	ages.Store(teen.ID, 17)
	ages.Store(unknown.ID, -1)
	video := publishedVideo(t, &creator)
	c := postComment(t, &best, video, "the best comment", nil)
	gift := func(as *user, c api.Comment, id uuid.UUID, count int, idem string) response {
		t.Helper()
		return do(t, req{method: "POST", path: path(c, "/gifts"), as: as, idem: idem, body: map[string]any{"gift_id": id, "count": count}})
	}
	if r := gift(&creator, c, giftStar, 1, uuid.NewString()); r.Status != 422 {
		t.Fatalf("no coins: %d %s", r.Status, r.Body)
	}
	buyCoins(t, &creator, pack1400ETB)
	buyCoins(t, &best, pack1400ETB)

	// Only the creator, never themselves, only adults, only gifts on sale.
	expect(t, gift(&best, c, giftStar, 1, uuid.NewString()), 403)
	own := postComment(t, &creator, video, "my own", nil)
	expect(t, gift(&creator, own, giftStar, 1, uuid.NewString()), 422)
	for _, u := range []*user{&teen, &unknown} {
		r := gift(&creator, postComment(t, u, video, "hi "+u.ID.String(), nil), giftStar, 1, uuid.NewString())
		expect(t, r, 422)
		if p := r.problem(t); p.Title != "This person can't receive gifts" {
			t.Fatalf("problem = %+v", p)
		}
	}
	expect(t, gift(&creator, c, uuid.New(), 1, uuid.NewString()), 400)
	expect(t, gift(&creator, c, giftStar, 0, uuid.NewString()), 400)
	if w := wallet(t, &creator); w != 1400 {
		t.Fatalf("refusals cost coins: %d", w)
	}

	// 2 Stars; a retried request sends them once.
	idem := uuid.NewString()
	r := gift(&creator, c, giftStar, 2, idem)
	expect(t, r, 201)
	expect(t, gift(&creator, c, giftStar, 2, idem), 201)
	var sent api.CommentGiftSent
	r.json(t, &sent)
	if sent.Coins != 40 || sent.Balance != 1360 || sent.CommentId != c.Id {
		t.Fatalf("sent = %+v", sent)
	}
	expect(t, gift(&creator, c, giftRose, 1, uuid.NewString()), 201)
	if w := wallet(t, &creator); w != 1359 {
		t.Fatalf("wallet = %d, want 1359", w)
	}

	// Everyone sees the gift on the comment; its author earns from it.
	for _, x := range commentsOf(t, &teen, video, "?sort=top").Items {
		switch {
		case x.Id == c.Id && (x.Gifts == nil || x.Gifts.Coins != 41 || x.Gifts.Count != 3 || x.Gifts.Name != "Star"):
			t.Fatalf("gifts = %+v", x.Gifts)
		case x.Id != c.Id && x.Gifts != nil:
			t.Fatalf("gifts on another comment: %+v", x)
		}
	}
	if e := earnings(t, &best); e.Diamonds != 41 || e.OnHold != 20 {
		t.Fatalf("earnings = %+v", e)
	}
	recv := commentCall[api.GiftSendPage](t, req{method: "GET", path: "/v1/coins/earnings/gifts", as: &best}, 200)
	if len(recv.Items) != 2 || recv.Items[0].StreamId != nil || recv.Items[0].CommentId == nil || *recv.Items[0].CommentId != c.Id || *recv.Items[0].VideoId != video {
		t.Fatalf("received = %+v", recv.Items)
	}
	if n := hasNotification(t, &best, "comment_gift", c.Id); n.ActorId == nil || *n.ActorId != creator.ID || (n.Status != "Star" && n.Status != "Rose") {
		t.Fatalf("notification = %+v", n)
	}
	// Deleting the comment keeps what it earned.
	expect(t, do(t, req{method: "DELETE", path: path(c, ""), as: &best}), 204)
	if e := earnings(t, &best); e.Diamonds != 41 {
		t.Fatalf("earnings after delete = %+v", e)
	}
}
