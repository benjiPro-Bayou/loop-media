// Package social owns comments, follows, likes, saves and blocks. It
// checks video visibility through the content module's Service and user
// existence through the users module's Service.
package social

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/content"
	"github.com/benjipro-bayou/loop-media/backend/internal/moderation/rules"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
	"github.com/benjipro-bayou/loop-media/backend/internal/social/store"
	"github.com/benjipro-bayou/loop-media/backend/internal/users"
)

// Service is the social module's public interface.
type Service interface {
	CommentService
	SetFollow(ctx context.Context, userID uuid.UUID, on bool) (requested bool, err error)
	// AnswerFollow, RemoveFollower and AcceptAllFollows manage who follows
	// the caller (ADR 0063).
	AnswerFollow(ctx context.Context, follower uuid.UUID, accept bool) error
	RemoveFollower(ctx context.Context, follower uuid.UUID) error
	AcceptAllFollows(ctx context.Context) error
	// HiddenFrom returns those of owners whose videos viewer may not see:
	// private accounts they do not follow. For other modules' own checks.
	HiddenFrom(ctx context.Context, viewer uuid.UUID, owners []uuid.UUID) ([]uuid.UUID, error)
	SetBlock(ctx context.Context, userID uuid.UUID, on bool) error
	SetLike(ctx context.Context, videoID uuid.UUID, on bool) error
	SetSave(ctx context.Context, videoID uuid.UUID, on bool) error
	// SetRepost puts someone else's public video on the caller's profile
	// (on) or takes it off (ADR 0067).
	SetRepost(ctx context.Context, videoID uuid.UUID, on bool) error
	// SetPostNotifications turns on or off being told when a user the caller
	// follows posts (ADR 0067).
	SetPostNotifications(ctx context.Context, userID uuid.UUID, on bool) error
	// PostFollowers lists who asked to hear about creator's posts: everyone,
	// or friendsOnly those creator follows back. No caller check.
	PostFollowers(ctx context.Context, creator uuid.UUID, friendsOnly bool) ([]uuid.UUID, error)
	// Suggested lists whom a user's followers also follow, for the caller.
	Suggested(ctx context.Context, userID uuid.UUID, limit int32) ([]uuid.UUID, error)
	ProfileStats(ctx context.Context, userID uuid.UUID) (ProfileStats, error)
	VideoStats(ctx context.Context, videoID uuid.UUID) (VideoStats, error)
	// Blocked reports whether either user has blocked the other. For other
	// modules' own checks; it reveals nothing to a caller by itself.
	Blocked(ctx context.Context, a, b uuid.UUID) (bool, error)
	// Follows reports whether follower follows followee. For other
	// modules' own checks.
	Follows(ctx context.Context, follower, followee uuid.UUID) (bool, error)
	// List returns one page of IDs, latest first (ADR 0062). Whether the
	// caller may see the list is the caller's check.
	List(ctx context.Context, kind ListKind, userID uuid.UUID, after *httpx.Cursor, limit int) (ids []uuid.UUID, next *string, err error)
	// EngagementAsOf counts each video's likes, comments and saves made up
	// to asOf (For You feed, ADR 0056).
	EngagementAsOf(ctx context.Context, ids []uuid.UUID, asOf time.Time) (map[uuid.UUID]Engagement, error)
	// FollowingAsOf lists whom follower followed up to asOf.
	FollowingAsOf(ctx context.Context, follower uuid.UUID, asOf time.Time) ([]uuid.UUID, error)
	// FollowedIDs lists everyone user follows, and those of them who
	// follow back.
	FollowedIDs(ctx context.Context, user uuid.UUID) (followed, friends []uuid.UUID, err error)
	// BlockedIDs lists the users user blocked or was blocked by.
	BlockedIDs(ctx context.Context, user uuid.UUID) ([]uuid.UUID, error)
}

// Engagement is a video's counts for ranking.
type Engagement struct {
	Likes, Comments, Saves int64
}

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
