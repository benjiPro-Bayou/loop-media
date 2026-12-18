package social

import (
	"time"

	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/db"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
	"github.com/benjipro-bayou/loop-media/backend/internal/social/store"
)

// ProfileStats are a user's public counts and the caller's relation to them.
type ProfileStats struct {
	Followers, Following, Likes int64
	ViewerFollows, ViewerBlocks bool
}

// VideoStats are a video's counts and the caller's own like and save.
type VideoStats struct {
	Likes, Comments, Saves int64
	Liked, Saved           bool
}

// SetFollow follows (on) or unfollows a user. Following yourself, a user
// who blocked you or a user you blocked is refused. Repeating is a no-op.
func (s *service) SetFollow(ctx context.Context, userID uuid.UUID, on bool) error {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return err
	}
	if userID == p.UserID {
		return httpx.Unprocessable("self-action", "Not allowed on yourself", "you cannot follow yourself")
	}
	if _, err := s.users.Get(ctx, userID); err != nil {
		return err
	}
	if !on {
		return s.q.Unfollow(ctx, store.UnfollowParams{FollowerID: p.UserID, FolloweeID: userID})
	}
	blocked, err := s.q.IsBlockedEitherWay(ctx, store.IsBlockedEitherWayParams{A: p.UserID, B: userID})
	if err != nil {
		return err
	}
	if blocked {
		return httpx.Forbidden("one of you has blocked the other")
	}
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		n, err := s.q.WithTx(tx).Follow(ctx, store.FollowParams{FollowerID: p.UserID, FolloweeID: userID})
		if err != nil || n == 0 {
			return err // already following: no second event
		}
		_, err = events.Write(ctx, tx, events.Event{Subject: events.SubjectUserFollowed, Payload: map[string]any{
			"follower_id": p.UserID, "followee_id": userID,
		}})
		return err
	})
}

// SetBlock blocks (on) or unblocks a user. Blocking also removes follows
// in both directions.
func (s *service) SetBlock(ctx context.Context, userID uuid.UUID, on bool) error {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return err
	}
	if userID == p.UserID {
		return httpx.Unprocessable("self-action", "Not allowed on yourself", "you cannot block yourself")
	}
	if _, err := s.users.Get(ctx, userID); err != nil {
		return err
	}
	if !on {
		return s.q.Unblock(ctx, store.UnblockParams{BlockerID: p.UserID, BlockedID: userID})
	}
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.Block(ctx, store.BlockParams{BlockerID: p.UserID, BlockedID: userID}); err != nil {
			return err
		}
		if err := q.Unfollow(ctx, store.UnfollowParams{FollowerID: p.UserID, FolloweeID: userID}); err != nil {
			return err
		}
		return q.Unfollow(ctx, store.UnfollowParams{FollowerID: userID, FolloweeID: p.UserID})
	})
}

// SetLike likes (on) or unlikes a published video.
func (s *service) SetLike(ctx context.Context, videoID uuid.UUID, on bool) error {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return err
	}
	v, err := s.publishedVideo(ctx, videoID)
	if err != nil {
		return err
	}
	if !on {
		return s.q.Unlike(ctx, store.UnlikeParams{UserID: p.UserID, VideoID: videoID})
	}
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		n, err := s.q.WithTx(tx).Like(ctx, store.LikeParams{UserID: p.UserID, VideoID: videoID, CreatorID: v.CreatorID})
		if err != nil || n == 0 {
			return err // already liked: no second event
		}
		_, err = events.Write(ctx, tx, events.Event{Subject: events.SubjectVideoLiked, Payload: map[string]any{
			"user_id": p.UserID, "video_id": videoID, "creator_id": v.CreatorID,
		}})
		return err
	})
}

// SetSave saves (on) or unsaves a published video for the caller.
func (s *service) SetSave(ctx context.Context, videoID uuid.UUID, on bool) error {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return err
	}
	if _, err := s.publishedVideo(ctx, videoID); err != nil {
		return err
	}
	if !on {
		return s.q.Unsave(ctx, store.UnsaveParams{UserID: p.UserID, VideoID: videoID})
	}
	return s.q.Save(ctx, store.SaveParams{UserID: p.UserID, VideoID: videoID})
}

// ProfileStats returns a user's counts and whether the caller follows or
// blocks them.
func (s *service) ProfileStats(ctx context.Context, userID uuid.UUID) (ProfileStats, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return ProfileStats{}, err
	}
	r, err := s.q.ProfileStats(ctx, store.ProfileStatsParams{UserID: userID, ViewerID: p.UserID})
	if err != nil {
		return ProfileStats{}, err
	}
	return ProfileStats{Followers: r.Followers, Following: r.Following, Likes: r.Likes, ViewerFollows: r.ViewerFollows, ViewerBlocks: r.ViewerBlocks}, nil
}

// VideoStats returns a visible video's counts and the caller's like and save.
func (s *service) VideoStats(ctx context.Context, videoID uuid.UUID) (VideoStats, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return VideoStats{}, err
	}
	if _, err := s.videos.Get(ctx, videoID); err != nil {
		return VideoStats{}, err
	}
	r, err := s.q.VideoStats(ctx, store.VideoStatsParams{VideoID: videoID, ViewerID: p.UserID})
	if err != nil {
		return VideoStats{}, err
	}
	return VideoStats{Likes: r.Likes, Comments: r.Comments, Saves: r.Saves, Liked: r.Liked, Saved: r.Saved}, nil
}

// CommentExists reports whether a comment exists (for reports).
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

func (s *service) Blocked(ctx context.Context, a, b uuid.UUID) (bool, error) {
	return s.q.IsBlockedEitherWay(ctx, store.IsBlockedEitherWayParams{A: a, B: b})
}

func (s *service) Follows(ctx context.Context, follower, followee uuid.UUID) (bool, error) {
	return s.q.IsFollowing(ctx, store.IsFollowingParams{FollowerID: follower, FolloweeID: followee})
}

func (s *service) EngagementAsOf(ctx context.Context, ids []uuid.UUID, asOf time.Time) (map[uuid.UUID]Engagement, error) {
	out := make(map[uuid.UUID]Engagement, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.q.EngagementAsOf(ctx, store.EngagementAsOfParams{VideoIds: ids, AsOf: asOf})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.VideoID] = Engagement{Likes: r.Likes, Comments: r.Comments, Saves: r.Saves}
	}
	return out, nil
}

func (s *service) FollowingAsOf(ctx context.Context, follower uuid.UUID, asOf time.Time) ([]uuid.UUID, error) {
	return s.q.FollowingAsOf(ctx, store.FollowingAsOfParams{FollowerID: follower, AsOf: asOf})
}

func (s *service) BlockedIDs(ctx context.Context, user uuid.UUID) ([]uuid.UUID, error) {
	return s.q.BlockedEitherWayIDs(ctx, user)
}
