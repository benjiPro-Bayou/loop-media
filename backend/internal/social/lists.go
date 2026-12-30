package social

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
	"github.com/benjipro-bayou/loop-media/backend/internal/social/store"
)

// ListKind is one of a user's lists.
type ListKind int

// The lists of a user (ADR 0062).
const (
	ListLiked     ListKind = iota // videos they liked
	ListSaved                     // videos they saved
	ListBlocked                   // people they blocked
	ListFollowers                 // people who follow them
	ListFollowing                 // people they follow
	ListRequests                  // people asking to follow them (ADR 0063)
	ListReposted                  // videos they reposted (ADR 0067)
)

type listed struct {
	ID uuid.UUID
	At time.Time
}

func (s *service) List(ctx context.Context, kind ListKind, userID uuid.UUID, after *httpx.Cursor, limit int) ([]uuid.UUID, *string, error) {
	if _, err := authz.FromContext(ctx); err != nil {
		return nil, nil, err
	}
	// The queries take the same arguments and return the same columns.
	arg := store.ListLikesParams{UserID: userID, RowLimit: httpx.RowLimit(limit)}
	if after != nil {
		arg.AfterAt, arg.AfterID = &after.At, uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	var rows []listed
	var err error
	switch kind {
	case ListLiked:
		rows, err = collect(s.q.ListLikes(ctx, arg))
	case ListSaved:
		rows, err = collect(s.q.ListSaves(ctx, store.ListSavesParams(arg)))
	case ListBlocked:
		rows, err = collect(s.q.ListBlocks(ctx, store.ListBlocksParams(arg)))
	case ListFollowers:
		rows, err = collect(s.q.ListFollowers(ctx, store.ListFollowersParams(arg)))
	case ListFollowing:
		rows, err = collect(s.q.ListFollowing(ctx, store.ListFollowingParams(arg)))
	case ListReposted:
		rows, err = collect(s.q.ListReposts(ctx, store.ListRepostsParams(arg)))
	case ListRequests:
		rows, err = collect(s.q.ListFollowRequests(ctx, store.ListFollowRequestsParams(arg)))
	}
	if err != nil {
		return nil, nil, err
	}
	page := httpx.BuildPage(rows, limit, func(l listed) httpx.Cursor { return httpx.Cursor{At: l.At, ID: l.ID} })
	ids := make([]uuid.UUID, len(page.Items))
	for i, l := range page.Items {
		ids[i] = l.ID
	}
	return ids, page.NextCursor, nil
}

func collect[T ~struct {
	ID        uuid.UUID
	CreatedAt time.Time
}](rows []T, err error) ([]listed, error) {
	out := make([]listed, len(rows))
	for i, r := range rows {
		v := struct {
			ID        uuid.UUID
			CreatedAt time.Time
		}(r)
		out[i] = listed{ID: v.ID, At: v.CreatedAt}
	}
	return out, err
}
