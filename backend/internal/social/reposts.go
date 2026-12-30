package social

import (
	"context"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/internal/content"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
	"github.com/benjipro-bayou/loop-media/backend/internal/social/store"
)

// Reposts, post notifications and suggested accounts (ADR 0067).

func (s *service) SetRepost(ctx context.Context, videoID uuid.UUID, on bool) error {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return err
	}
	if !on {
		// Also when the video is gone meanwhile.
		return s.q.Unrepost(ctx, store.UnrepostParams{UserID: p.UserID, VideoID: videoID})
	}
	v, err := s.publishedVideo(ctx, videoID)
	if err != nil {
		return err
	}
	if v.CreatorID == p.UserID {
		return httpx.Unprocessable("self-action", "Not allowed on your own video", "it is on your profile already")
	}
	if v.Options.Audience != content.AudienceEveryone {
		return httpx.Unprocessable("video-not-public", "Not for everyone", "only public videos can be reposted")
	}
	return s.q.Repost(ctx, store.RepostParams{UserID: p.UserID, VideoID: videoID})
}

func (s *service) SetPostNotifications(ctx context.Context, userID uuid.UUID, on bool) error {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return err
	}
	if on {
		if _, err := s.users.Get(ctx, userID); err != nil {
			return err
		}
	}
	n, err := s.q.SetPostNotifications(ctx, store.SetPostNotificationsParams{Notify: on, FollowerID: p.UserID, FolloweeID: userID})
	if err != nil {
		return err
	}
	if on && n == 0 {
		return httpx.Unprocessable("not-following", "Not following", "follow them first")
	}
	return nil
}

func (s *service) PostFollowers(ctx context.Context, creator uuid.UUID, friendsOnly bool) ([]uuid.UUID, error) {
	rows, err := s.q.PostFollowers(ctx, creator)
	if err != nil {
		return nil, err
	}
	out := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		if r.Mutual || !friendsOnly {
			out = append(out, r.FollowerID)
		}
	}
	return out, nil
}

func (s *service) Suggested(ctx context.Context, userID uuid.UUID, limit int32) ([]uuid.UUID, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.q.SuggestedIDs(ctx, store.SuggestedIDsParams{UserID: userID, ViewerID: p.UserID, RowLimit: limit})
	if err != nil {
		return nil, err
	}
	out := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		out[i] = r.ID
	}
	return out, nil
}
