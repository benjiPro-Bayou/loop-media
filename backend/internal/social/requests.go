package social

import (
	"context"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/db"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
	"github.com/benjipro-bayou/loop-media/backend/internal/social/store"
)

// Follow requests: a private account approves who follows it (ADR 0063).

// follow makes follower follow followee and announces it once. approved
// says the followee let them in, so they are told instead of the followee.
func follow(ctx context.Context, tx pgx.Tx, q *store.Queries, follower, followee uuid.UUID, approved bool) error {
	n, err := q.Follow(ctx, store.FollowParams{FollowerID: follower, FolloweeID: followee})
	if err != nil || n == 0 {
		return err // already following: no second event
	}
	_, err = events.Write(ctx, tx, events.Event{Subject: events.SubjectUserFollowed, Payload: map[string]any{
		"follower_id": follower, "followee_id": followee, "approved": approved,
	}})
	return err
}

// AnswerFollow accepts or declines a request to follow the caller.
func (s *service) AnswerFollow(ctx context.Context, follower uuid.UUID, accept bool) error {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return err
	}
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		n, err := q.DeleteFollowRequest(ctx, store.DeleteFollowRequestParams{FollowerID: follower, FolloweeID: p.UserID})
		if err != nil || !accept {
			return err
		}
		if n == 0 {
			// Accepting twice is fine; accepting what was withdrawn is not.
			on, err := q.IsFollowing(ctx, store.IsFollowingParams{FollowerID: follower, FolloweeID: p.UserID})
			if err != nil || on {
				return err
			}
			return httpx.NotFound("this request was withdrawn")
		}
		return follow(ctx, tx, q, follower, p.UserID, true)
	})
}

// RemoveFollower makes someone stop following the caller. They are not told.
func (s *service) RemoveFollower(ctx context.Context, follower uuid.UUID) error {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return err
	}
	return s.q.Unfollow(ctx, store.UnfollowParams{FollowerID: follower, FolloweeID: p.UserID})
}

// acceptBatch bounds one transaction of AcceptAllFollows.
const acceptBatch = 200

// AcceptAllFollows lets in everyone waiting to follow the caller, whose
// account is now public.
func (s *service) AcceptAllFollows(ctx context.Context) error {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return err
	}
	for {
		var n int
		err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
			q := s.q.WithTx(tx)
			ids, err := q.TakeFollowRequests(ctx, store.TakeFollowRequestsParams{FolloweeID: p.UserID, RowLimit: acceptBatch})
			if err != nil {
				return err
			}
			n = len(ids)
			for _, id := range ids {
				if err := follow(ctx, tx, q, id, p.UserID, true); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil || n < acceptBatch {
			return err
		}
	}
}

// HiddenFrom returns those of owners whose videos viewer may not see:
// private accounts they do not follow, and closed ones (ADR 0066).
func (s *service) HiddenFrom(ctx context.Context, viewer uuid.UUID, owners []uuid.UUID) ([]uuid.UUID, error) {
	hidden, err := s.users.ClosedAmong(ctx, owners)
	if err != nil {
		return nil, err
	}
	private, err := s.users.PrivateAmong(ctx, owners)
	if err != nil {
		return nil, err
	}
	if len(private) == 0 {
		return hidden, nil
	}
	followed, err := s.q.FollowedAmong(ctx, store.FollowedAmongParams{FollowerID: viewer, UserIds: private})
	if err != nil {
		return nil, err
	}
	for _, id := range private {
		if id != viewer && !slices.Contains(followed, id) && !slices.Contains(hidden, id) {
			hidden = append(hidden, id)
		}
	}
	return hidden, nil
}
