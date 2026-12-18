// Package social owns comments, follows, likes, saves and blocks. It
// checks video visibility through the content module's Service and user
// existence through the users module's Service.
package social

import (
	"context"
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

// Comment is a comment on a video.
type Comment struct {
	ID        uuid.UUID
	VideoID   uuid.UUID
	AuthorID  uuid.UUID
	Body      string
	CreatedAt time.Time
}

// MaxCommentRunes is the longest comment accepted.
const MaxCommentRunes = 2000

// Service is the social module's public interface.
type Service interface {
	CreateComment(ctx context.Context, videoID uuid.UUID, body string) (Comment, error)
	ListComments(ctx context.Context, videoID uuid.UUID, after *httpx.Cursor, limit int) (httpx.Page[Comment], error)
	SetFollow(ctx context.Context, userID uuid.UUID, on bool) error
	SetBlock(ctx context.Context, userID uuid.UUID, on bool) error
	SetLike(ctx context.Context, videoID uuid.UUID, on bool) error
	SetSave(ctx context.Context, videoID uuid.UUID, on bool) error
	ProfileStats(ctx context.Context, userID uuid.UUID) (ProfileStats, error)
	VideoStats(ctx context.Context, videoID uuid.UUID) (VideoStats, error)
	CommentExists(ctx context.Context, id uuid.UUID) error
	// Blocked reports whether either user has blocked the other. For other
	// modules' own checks; it reveals nothing to a caller by itself.
	Blocked(ctx context.Context, a, b uuid.UUID) (bool, error)
	// Follows reports whether follower follows followee. For other
	// modules' own checks.
	Follows(ctx context.Context, follower, followee uuid.UUID) (bool, error)
	// EngagementAsOf counts each video's likes, comments and saves made up
	// to asOf (For You feed, ADR 0056).
	EngagementAsOf(ctx context.Context, ids []uuid.UUID, asOf time.Time) (map[uuid.UUID]Engagement, error)
	// FollowingAsOf lists whom follower followed up to asOf.
	FollowingAsOf(ctx context.Context, follower uuid.UUID, asOf time.Time) ([]uuid.UUID, error)
	// BlockedIDs lists the users user blocked or was blocked by.
	BlockedIDs(ctx context.Context, user uuid.UUID) ([]uuid.UUID, error)
}

// Engagement is a video's counts for ranking.
type Engagement struct {
	Likes, Comments, Saves int64
}

// Comment spam limits (ADR 0057), per author.
const (
	SpamWindow           = 10 * time.Minute
	MaxSameComments      = 3  // identical comments in the window
	MaxCommentsPerWindow = 40 // comments of any kind in the window
)

// New returns the PostgreSQL-backed service. filter screens comments
// (ADR 0024); nil means no screening.
func New(pool *pgxpool.Pool, videos content.Service, people users.Service, filter rules.Filter, opts ...Option) Service {
	if filter == nil {
		filter = rules.None{}
	}
	s := &service{pool: pool, q: store.New(pool), videos: videos, users: people, filter: filter}
	for _, o := range opts {
		o(s)
	}
	return s
}

// Option configures the service.
type Option func(*service)

// WithSettings enforces creators' comment settings (ADR 0042).
func WithSettings(f users.SettingsFunc) Option { return func(s *service) { s.settings = f } }

type service struct {
	pool     *pgxpool.Pool
	q        *store.Queries
	videos   content.Service
	users    users.Service
	filter   rules.Filter
	settings users.SettingsFunc
}

// mayComment applies the creator's "who can comment" setting.
func (s *service) mayComment(ctx context.Context, creator, author uuid.UUID) error {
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

// publishedVideo returns a video that accepts likes and saves.
func (s *service) publishedVideo(ctx context.Context, id uuid.UUID) (content.Video, error) {
	v, err := s.videos.Get(ctx, id)
	if err != nil {
		return v, err
	}
	if v.State != content.StatePublished {
		return v, httpx.Conflict("only published videos can be liked or saved")
	}
	return v, nil
}

func toComment(c store.SocialComment) Comment {
	return Comment{ID: c.ID, VideoID: c.VideoID, AuthorID: c.AuthorID, Body: c.Body, CreatedAt: c.CreatedAt}
}

func (s *service) CreateComment(ctx context.Context, videoID uuid.UUID, body string) (Comment, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return Comment{}, err
	}
	if err := authz.RequireNotRestricted(ctx); err != nil {
		return Comment{}, err
	}
	body = strings.TrimSpace(body)
	if body == "" || utf8.RuneCountInString(body) > MaxCommentRunes {
		return Comment{}, httpx.Validation("", httpx.FieldError{Field: "body", Message: "must be 1 to 2000 characters"})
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
		c, err := s.q.WithTx(tx).InsertComment(ctx, store.InsertCommentParams{
			ID: uuid.New(), VideoID: videoID, AuthorID: p.UserID, Body: body,
		})
		if err != nil {
			return err
		}
		if _, err := events.Write(ctx, tx, events.Event{Subject: events.SubjectCommentCreated, Payload: map[string]any{
			"comment_id": c.ID, "video_id": c.VideoID, "author_id": c.AuthorID, "creator_id": v.CreatorID,
			// For @mentions (ADR 0042); consumers keep no copy of it.
			"body": c.Body,
		}}); err != nil {
			return err
		}
		if err := s.filter.Review(ctx, tx, verdict, p.UserID, rules.Target{Type: "comment", ID: c.ID}); err != nil {
			return err
		}
		out = toComment(c)
		return nil
	})
	return out, err
}

func (s *service) ListComments(ctx context.Context, videoID uuid.UUID, after *httpx.Cursor, limit int) (httpx.Page[Comment], error) {
	if _, err := s.videos.Get(ctx, videoID); err != nil {
		return httpx.Page[Comment]{}, err
	}
	arg := store.ListCommentsParams{VideoID: videoID, RowLimit: httpx.RowLimit(limit)}
	if after != nil {
		arg.AfterAt = &after.At
		arg.AfterID = uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.q.ListComments(ctx, arg)
	if err != nil {
		return httpx.Page[Comment]{}, err
	}
	cs := make([]Comment, len(rows))
	for i, r := range rows {
		cs[i] = toComment(r)
	}
	return httpx.BuildPage(cs, limit, func(c Comment) httpx.Cursor { return httpx.Cursor{At: c.CreatedAt, ID: c.ID} }), nil
}
