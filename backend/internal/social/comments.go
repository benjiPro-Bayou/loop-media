package social

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/content"
	"github.com/benjipro-bayou/loop-media/backend/internal/moderation/rules"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/db"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
	"github.com/benjipro-bayou/loop-media/backend/internal/social/store"
	"github.com/benjipro-bayou/loop-media/backend/internal/users"
)

// Comment is a comment on a video, or a reply to one (ADR 0059).
type Comment struct {
	ID       uuid.UUID
	VideoID  uuid.UUID
	AuthorID uuid.UUID
	// ParentID is the comment this one replies to. Replies are one level
	// deep: a reply to a reply hangs under the same top comment.
	ParentID  *uuid.UUID
	Body      string
	CreatedAt time.Time
	EditedAt  *time.Time
	Likes     int64
	Replies   int64
	// Liked is the caller's own like.
	Liked  bool
	Pinned bool
}

// ReviewComment is a comment as moderators see it: deleted ones too, with
// what it said before each edit.
type ReviewComment struct {
	ID, VideoID, AuthorID uuid.UUID
	Body                  string
	CreatedAt             time.Time
	EditedAt, DeletedAt   *time.Time
	Earlier               []CommentVersion
}

// CommentVersion is what a comment said until ReplacedAt.
type CommentVersion struct {
	Body       string
	ReplacedAt time.Time
}

// MaxCommentRunes is the longest comment accepted.
const MaxCommentRunes = 2000

// Comment spam limits (ADR 0057), per author.
const (
	SpamWindow           = 10 * time.Minute
	MaxSameComments      = 3  // identical comments in the window
	MaxCommentsPerWindow = 40 // comments of any kind in the window
)

// How long moderators can still see a deleted comment, and what a comment
// said before an edit.
const (
	DeletedCommentRetention = 30 * 24 * time.Hour
	CommentVersionRetention = 90 * 24 * time.Hour
)

// CommentSort is the order of a comment list.
type CommentSort string

// Orders.
const (
	SortOldest CommentSort = "oldest"
	// SortTop is the pinned comment, then the most liked first.
	SortTop CommentSort = "top"
)

// CommentService is the comment part of Service.
type CommentService interface {
	// CreateComment posts a comment, or a reply when parent is set.
	CreateComment(ctx context.Context, videoID uuid.UUID, parent *uuid.UUID, body string) (Comment, error)
	// ListComments lists a video's top-level comments.
	ListComments(ctx context.Context, videoID uuid.UUID, sort CommentSort, after *httpx.Cursor, limit int) (httpx.Page[Comment], error)
	// ListReplies lists the replies to a comment, oldest first.
	ListReplies(ctx context.Context, commentID uuid.UUID, after *httpx.Cursor, limit int) (httpx.Page[Comment], error)
	// Comment returns a comment and its video, if the caller may watch it.
	Comment(ctx context.Context, id uuid.UUID) (Comment, content.Video, error)
	// EditComment changes the caller's own comment.
	EditComment(ctx context.Context, id uuid.UUID, body string) (Comment, error)
	// DeleteComment removes a comment and its replies: its author's or,
	// on their own video, the creator's choice.
	DeleteComment(ctx context.Context, id uuid.UUID) error
	// SetCommentLike likes (on) or unlikes a comment.
	SetCommentLike(ctx context.Context, id uuid.UUID, on bool) error
	// SetCommentPin pins (on) or unpins a comment on the caller's video.
	// Pinning replaces the comment pinned before.
	SetCommentPin(ctx context.Context, id uuid.UUID, on bool) error
	// CommentExists reports whether a comment exists (for reports).
	CommentExists(ctx context.Context, id uuid.UUID) error
	// ReviewComment returns a comment for moderators, deleted or not.
	ReviewComment(ctx context.Context, id uuid.UUID) (ReviewComment, error)
	// TakeDownComment removes a comment for moderators. Repeating it, or
	// removing a comment that is already gone, changes nothing.
	TakeDownComment(ctx context.Context, id uuid.UUID) error
}

// toComment converts the read queries' rows, which share their columns.
func toComment(c store.GetCommentViewRow) Comment {
	out := Comment{ID: c.ID, VideoID: c.VideoID, AuthorID: c.AuthorID, Body: c.Body, CreatedAt: c.CreatedAt, EditedAt: c.EditedAt,
		Likes: c.LikesCount, Replies: c.RepliesCount, Liked: c.Liked, Pinned: c.Pinned}
	if c.ParentID.Valid {
		out.ParentID = &c.ParentID.UUID
	}
	return out
}

// mayComment applies blocks and the creator's "who can comment" setting.
func (s *service) mayComment(ctx context.Context, creator, author uuid.UUID) error {
	blocked, err := s.Blocked(ctx, creator, author)
	if err != nil {
		return err
	}
	if blocked {
		return httpx.Forbidden("one of you has blocked the other")
	}
	if s.settings == nil {
		return nil
	}
	st, err := s.settings(ctx, creator)
	if err != nil {
		return err
	}
	ok, err := users.Reaches(ctx, st.Privacy.Comments, creator, author, s.Follows)
	if err != nil {
		return err
	}
	if !ok {
		return httpx.Unprocessable("comments-restricted", "Comments are limited", "the creator only takes comments from some people")
	}
	return nil
}

func commentBody(body string) (string, error) {
	body = strings.TrimSpace(body)
	if body == "" || utf8.RuneCountInString(body) > MaxCommentRunes {
		return "", httpx.Validation("", httpx.FieldError{Field: "body", Message: "must be 1 to 2000 characters"})
	}
	return body, nil
}

func (s *service) CreateComment(ctx context.Context, videoID uuid.UUID, parent *uuid.UUID, body string) (Comment, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return Comment{}, err
	}
	if err := authz.RequireNotRestricted(ctx); err != nil {
		return Comment{}, err
	}
	if body, err = commentBody(body); err != nil {
		return Comment{}, err
	}
	v, err := s.videos.Get(ctx, videoID)
	if err != nil {
		return Comment{}, err
	}
	if v.State != content.StatePublished {
		return Comment{}, httpx.Conflict("comments open when the video is published")
	}
	if !v.Options.AllowComments && v.CreatorID != p.UserID {
		return Comment{}, httpx.Unprocessable("comments-off", "Comments are off", "the creator turned comments off for this video")
	}
	if err := s.mayComment(ctx, v.CreatorID, p.UserID); err != nil {
		return Comment{}, err
	}
	var top uuid.NullUUID
	var answered uuid.UUID // whose comment this replies to
	if parent != nil {
		if top, answered, err = s.replyTarget(ctx, videoID, *parent, p.UserID); err != nil {
			return Comment{}, err
		}
	}
	// Spam (ADR 0057): the same text over and over, or a burst.
	n, err := s.q.RecentCommentCounts(ctx, store.RecentCommentCountsParams{AuthorID: p.UserID, Body: body, SinceAt: time.Now().Add(-SpamWindow)})
	if err != nil {
		return Comment{}, err
	}
	if n.Same >= MaxSameComments {
		return Comment{}, httpx.Unprocessable("comment-repeated", "Comment repeated", "you posted this comment several times already; try writing something new")
	}
	if n.Total >= MaxCommentsPerWindow {
		return Comment{}, httpx.Unprocessable("comment-burst", "Too many comments", "you are commenting very fast; wait a few minutes")
	}
	verdict, err := s.filter.Screen(ctx, rules.SurfaceComment, p.UserID, body)
	if err != nil {
		return Comment{}, err
	}
	var out Comment
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if top.Valid {
			// The comment may be deleted while the reply is written.
			if _, err := q.LockComment(ctx, top.UUID); errors.Is(err, pgx.ErrNoRows) {
				return errParentGone
			} else if err != nil {
				return err
			}
		}
		c, err := q.InsertComment(ctx, store.InsertCommentParams{ID: uuid.New(), VideoID: videoID, AuthorID: p.UserID, ParentID: top, Body: body})
		if err != nil {
			return err
		}
		payload := map[string]any{
			"comment_id": c.ID, "video_id": c.VideoID, "author_id": c.AuthorID, "creator_id": v.CreatorID,
			// For @mentions (ADR 0042); consumers keep no copy of it.
			"body": c.Body,
		}
		if answered != uuid.Nil {
			payload["parent_author_id"] = answered
		}
		if _, err := events.Write(ctx, tx, events.Event{Subject: events.SubjectCommentCreated, Payload: payload}); err != nil {
			return err
		}
		if err := s.filter.Review(ctx, tx, verdict, p.UserID, rules.Target{Type: "comment", ID: c.ID}); err != nil {
			return err
		}
		out = Comment{ID: c.ID, VideoID: c.VideoID, AuthorID: c.AuthorID, Body: c.Body, CreatedAt: c.CreatedAt}
		if c.ParentID.Valid {
			out.ParentID = &c.ParentID.UUID
		}
		return nil
	})
	return out, err
}

var errParentGone = httpx.Validation("", httpx.FieldError{Field: "parent_id", Message: "is not a comment on this video"})

// replyTarget resolves the comment being answered to the top comment the
// reply hangs under and the author to notify.
func (s *service) replyTarget(ctx context.Context, videoID, parent, author uuid.UUID) (uuid.NullUUID, uuid.UUID, error) {
	c, err := s.q.GetComment(ctx, parent)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && c.VideoID != videoID) {
		return uuid.NullUUID{}, uuid.Nil, errParentGone
	} else if err != nil {
		return uuid.NullUUID{}, uuid.Nil, err
	}
	blocked, err := s.Blocked(ctx, c.AuthorID, author)
	if err != nil {
		return uuid.NullUUID{}, uuid.Nil, err
	}
	if blocked {
		return uuid.NullUUID{}, uuid.Nil, httpx.Forbidden("one of you has blocked the other")
	}
	if c.ParentID.Valid {
		return c.ParentID, c.AuthorID, nil
	}
	return uuid.NullUUID{UUID: c.ID, Valid: true}, c.AuthorID, nil
}

func (s *service) ListComments(ctx context.Context, videoID uuid.UUID, sort CommentSort, after *httpx.Cursor, limit int) (httpx.Page[Comment], error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return httpx.Page[Comment]{}, err
	}
	if _, err := s.videos.Get(ctx, videoID); err != nil {
		return httpx.Page[Comment]{}, err
	}
	if sort == SortTop {
		return s.topComments(ctx, videoID, p.UserID, after, limit)
	}
	arg := store.ListCommentsParams{VideoID: videoID, ViewerID: p.UserID, RowLimit: httpx.RowLimit(limit)}
	if after != nil {
		arg.AfterAt, arg.AfterID = &after.At, uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.q.ListComments(ctx, arg)
	if err != nil {
		return httpx.Page[Comment]{}, err
	}
	cs := make([]Comment, len(rows))
	for i, r := range rows {
		cs[i] = toComment(store.GetCommentViewRow(r))
	}
	return s.open(ctx, httpx.BuildPage(cs, limit, byTime))
}

// open leaves out comments of closed accounts (ADR 0066).
func (s *service) open(ctx context.Context, page httpx.Page[Comment]) (httpx.Page[Comment], error) {
	ids := make([]uuid.UUID, 0, len(page.Items))
	for _, c := range page.Items {
		ids = append(ids, c.AuthorID)
	}
	closed, err := s.users.ClosedAmong(ctx, ids)
	if err != nil {
		return httpx.Page[Comment]{}, err
	}
	page.Items = slices.DeleteFunc(page.Items, func(c Comment) bool { return slices.Contains(closed, c.AuthorID) })
	return page, nil
}

func byTime(c Comment) httpx.Cursor { return httpx.Cursor{At: c.CreatedAt, ID: c.ID} }

func (s *service) topComments(ctx context.Context, videoID, viewer uuid.UUID, after *httpx.Cursor, limit int) (httpx.Page[Comment], error) {
	arg := store.ListTopCommentsParams{VideoID: videoID, ViewerID: viewer, RowLimit: httpx.RowLimit(limit)}
	if after != nil {
		arg.AfterLikes, arg.AfterAt, arg.AfterID = after.N, &after.At, uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.q.ListTopComments(ctx, arg)
	if err != nil {
		return httpx.Page[Comment]{}, err
	}
	cs := make([]Comment, len(rows))
	for i, r := range rows {
		cs[i] = toComment(store.GetCommentViewRow(r))
	}
	page, err := s.open(ctx, httpx.BuildPage(cs, limit, func(c Comment) httpx.Cursor { return httpx.Cursor{N: c.Likes, At: c.CreatedAt, ID: c.ID} }))
	if err != nil || after != nil {
		return page, err
	}
	pin, err := s.q.PinnedCommentID(ctx, videoID)
	if errors.Is(err, pgx.ErrNoRows) {
		return page, nil
	} else if err != nil {
		return httpx.Page[Comment]{}, err
	}
	c, err := s.q.GetCommentView(ctx, store.GetCommentViewParams{ID: pin, ViewerID: viewer})
	if errors.Is(err, pgx.ErrNoRows) {
		return page, nil
	} else if err != nil {
		return httpx.Page[Comment]{}, err
	}
	blocked, err := s.Blocked(ctx, viewer, c.AuthorID)
	if err != nil {
		return httpx.Page[Comment]{}, err
	}
	if !blocked {
		page.Items = append([]Comment{toComment(c)}, page.Items...)
	}
	return s.open(ctx, page)
}

func (s *service) ListReplies(ctx context.Context, commentID uuid.UUID, after *httpx.Cursor, limit int) (httpx.Page[Comment], error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return httpx.Page[Comment]{}, err
	}
	if _, _, err := s.visible(ctx, commentID); err != nil {
		return httpx.Page[Comment]{}, err
	}
	arg := store.ListRepliesParams{ParentID: commentID, ViewerID: p.UserID, RowLimit: httpx.RowLimit(limit)}
	if after != nil {
		arg.AfterAt, arg.AfterID = &after.At, uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.q.ListReplies(ctx, arg)
	if err != nil {
		return httpx.Page[Comment]{}, err
	}
	cs := make([]Comment, len(rows))
	for i, r := range rows {
		cs[i] = toComment(store.GetCommentViewRow(r))
	}
	return s.open(ctx, httpx.BuildPage(cs, limit, byTime))
}

// visible returns a comment and its video if the caller may watch the
// video; anything else is a 404.
func (s *service) visible(ctx context.Context, id uuid.UUID) (store.SocialComment, content.Video, error) {
	c, err := s.q.GetComment(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, content.Video{}, httpx.NotFound("")
	}
	if err != nil {
		return c, content.Video{}, err
	}
	v, err := s.videos.Get(ctx, c.VideoID)
	return c, v, err
}

func (s *service) Comment(ctx context.Context, id uuid.UUID) (Comment, content.Video, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return Comment{}, content.Video{}, err
	}
	_, v, err := s.visible(ctx, id)
	if err != nil {
		return Comment{}, content.Video{}, err
	}
	c, err := s.view(ctx, id, p.UserID)
	return c, v, err
}

func (s *service) view(ctx context.Context, id, viewer uuid.UUID) (Comment, error) {
	c, err := s.q.GetCommentView(ctx, store.GetCommentViewParams{ID: id, ViewerID: viewer})
	if errors.Is(err, pgx.ErrNoRows) {
		return Comment{}, httpx.NotFound("")
	}
	if err != nil {
		return Comment{}, err
	}
	return toComment(c), nil
}

func (s *service) EditComment(ctx context.Context, id uuid.UUID, body string) (Comment, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return Comment{}, err
	}
	if err := authz.RequireNotRestricted(ctx); err != nil {
		return Comment{}, err
	}
	if body, err = commentBody(body); err != nil {
		return Comment{}, err
	}
	c, _, err := s.visible(ctx, id)
	if err != nil {
		return Comment{}, err
	}
	if c.AuthorID != p.UserID {
		return Comment{}, httpx.Forbidden("you can only edit your own comments")
	}
	verdict, err := s.filter.Screen(ctx, rules.SurfaceComment, p.UserID, body)
	if err != nil {
		return Comment{}, err
	}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		cur, err := q.LockComment(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("")
		}
		if err != nil || cur.Body == body {
			return err // unchanged: not an edit
		}
		if err := q.InsertCommentVersion(ctx, store.InsertCommentVersionParams{CommentID: id, Body: cur.Body}); err != nil {
			return err
		}
		if err := q.UpdateCommentBody(ctx, store.UpdateCommentBodyParams{ID: id, Body: body}); err != nil {
			return err
		}
		return s.filter.Review(ctx, tx, verdict, p.UserID, rules.Target{Type: "comment", ID: id})
	})
	if err != nil {
		return Comment{}, err
	}
	return s.view(ctx, id, p.UserID)
}

func (s *service) DeleteComment(ctx context.Context, id uuid.UUID) error {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return err
	}
	c, err := s.q.GetComment(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.NotFound("")
	}
	if err != nil {
		return err
	}
	// Authors can always take back their own words, even on a video they
	// can no longer watch.
	if c.AuthorID != p.UserID {
		v, err := s.videos.Get(ctx, c.VideoID)
		if err != nil {
			return err
		}
		if v.CreatorID != p.UserID {
			return httpx.Forbidden("only its author or the video's creator can delete a comment")
		}
	}
	return s.deleteComment(ctx, id, p.UserID)
}

func (s *service) deleteComment(ctx context.Context, id, by uuid.UUID) error {
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		// Waits for a reply being written, so it is hidden too.
		if _, err := q.LockComment(ctx, id); errors.Is(err, pgx.ErrNoRows) {
			return nil // deleted meanwhile
		} else if err != nil {
			return err
		}
		if err := q.UnpinComment(ctx, id); err != nil {
			return err
		}
		return q.DeleteComment(ctx, store.DeleteCommentParams{ID: id, DeletedBy: uuid.NullUUID{UUID: by, Valid: true}})
	})
}

func (s *service) SetCommentLike(ctx context.Context, id uuid.UUID, on bool) error {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return err
	}
	c, _, err := s.visible(ctx, id)
	if err != nil {
		return err
	}
	if on {
		blocked, err := s.Blocked(ctx, p.UserID, c.AuthorID)
		if err != nil {
			return err
		}
		if blocked {
			return httpx.Forbidden("one of you has blocked the other")
		}
	}
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if _, err := q.LockComment(ctx, id); errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("")
		} else if err != nil {
			return err
		}
		var n int64
		var err error
		if on {
			n, err = q.InsertCommentLike(ctx, store.InsertCommentLikeParams{CommentID: id, UserID: p.UserID})
		} else {
			n, err = q.DeleteCommentLike(ctx, store.DeleteCommentLikeParams{CommentID: id, UserID: p.UserID})
			n = -n
		}
		if err != nil || n == 0 {
			return err // nothing changed
		}
		return q.AddCommentLikes(ctx, store.AddCommentLikesParams{ID: id, Delta: n})
	})
}

func (s *service) SetCommentPin(ctx context.Context, id uuid.UUID, on bool) error {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return err
	}
	c, v, err := s.visible(ctx, id)
	if err != nil {
		return err
	}
	if v.CreatorID != p.UserID {
		return httpx.Forbidden("only the video's creator can pin a comment")
	}
	if !on {
		return s.q.UnpinComment(ctx, id)
	}
	if c.ParentID.Valid {
		return httpx.Unprocessable("reply-not-pinnable", "Replies can't be pinned", "pin the comment it answers instead")
	}
	return s.q.PinComment(ctx, store.PinCommentParams{VideoID: c.VideoID, CommentID: id})
}

func (s *service) CommentExists(ctx context.Context, id uuid.UUID) error {
	if _, err := authz.FromContext(ctx); err != nil {
		return err
	}
	_, err := s.q.GetComment(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.NotFound("")
	}
	return err
}

func (s *service) ReviewComment(ctx context.Context, id uuid.UUID) (ReviewComment, error) {
	if _, err := authz.RequireRole(ctx, authz.RoleModerator); err != nil {
		return ReviewComment{}, err
	}
	c, err := s.q.GetCommentAny(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ReviewComment{}, httpx.NotFound("")
	}
	if err != nil {
		return ReviewComment{}, err
	}
	vs, err := s.q.ListCommentVersions(ctx, id)
	if err != nil {
		return ReviewComment{}, err
	}
	out := ReviewComment{ID: c.ID, VideoID: c.VideoID, AuthorID: c.AuthorID, Body: c.Body, CreatedAt: c.CreatedAt, EditedAt: c.EditedAt, DeletedAt: c.DeletedAt,
		Earlier: make([]CommentVersion, len(vs))}
	for i, v := range vs {
		out.Earlier[i] = CommentVersion{Body: v.Body, ReplacedAt: v.ReplacedAt}
	}
	return out, nil
}

func (s *service) TakeDownComment(ctx context.Context, id uuid.UUID) error {
	p, err := authz.RequireRole(ctx, authz.RoleModerator)
	if err != nil {
		return err
	}
	return s.deleteComment(ctx, id, p.UserID)
}

// PurgeComments deletes comments that were removed more than
// DeletedCommentRetention ago and old edit history. It is for the hourly
// retention job, never for a request handler.
func PurgeComments(ctx context.Context, pool *pgxpool.Pool, now time.Time) (int64, error) {
	q := store.New(pool)
	n, err := q.PurgeDeletedComments(ctx, now.Add(-DeletedCommentRetention))
	if err != nil {
		return n, err
	}
	v, err := q.PurgeCommentVersions(ctx, now.Add(-CommentVersionRetention))
	return n + v, err
}
