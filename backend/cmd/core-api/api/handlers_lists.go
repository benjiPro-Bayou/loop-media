package api

import (
	"context"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
	"github.com/benjipro-bayou/loop-media/backend/internal/social"
)

// Deleting a video, and the lists of videos and people (ADR 0062).

func (h *Handlers) DeleteVideo(ctx context.Context, req DeleteVideoRequestObject) (DeleteVideoResponseObject, error) {
	if err := h.S.Content.Delete(ctx, req.VideoId); err != nil {
		return nil, err
	}
	return DeleteVideo204Response{}, nil
}

func (h *Handlers) videoList(ctx context.Context, kind social.ListKind, user uuid.UUID, cursor *string, limit *int) (VideoPage, error) {
	after, err := httpx.DecodeCursor(cursor)
	if err != nil {
		return VideoPage{}, err
	}
	ids, next, err := h.S.Social.List(ctx, kind, user, after, httpx.PageSize(limit))
	if err != nil {
		return VideoPage{}, err
	}
	vs, err := h.S.Content.Watchable(ctx, ids)
	if err != nil {
		return VideoPage{}, err
	}
	out := VideoPage{Items: make([]Video, 0, len(vs)), NextCursor: next}
	// A video of someone who went private, or where one blocked the other,
	// is left out. Each creator is checked once a page.
	hidden := map[uuid.UUID]bool{}
	for _, v := range vs {
		hide, seen := hidden[v.CreatorID]
		if !seen {
			if hide, err = h.outOfSight(ctx, v.CreatorID); err != nil {
				return VideoPage{}, err
			}
			hidden[v.CreatorID] = hide
		}
		if !hide {
			out.Items = append(out.Items, h.videoOut(v))
		}
	}
	return out, nil
}

// outOfSight says whether the caller may not see another user's content:
// a private account they do not follow, or a block either way.
func (h *Handlers) outOfSight(ctx context.Context, owner uuid.UUID) (bool, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return true, err
	}
	if p.UserID == owner {
		return false, nil
	}
	if hide, err := h.hidden(ctx, owner); err != nil || hide {
		return hide, err
	}
	return h.S.Social.Blocked(ctx, p.UserID, owner)
}

func (h *Handlers) userList(ctx context.Context, kind social.ListKind, user uuid.UUID, cursor *string, limit *int) (UserPage, error) {
	after, err := httpx.DecodeCursor(cursor)
	if err != nil {
		return UserPage{}, err
	}
	ids, next, err := h.S.Social.List(ctx, kind, user, after, httpx.PageSize(limit))
	if err != nil {
		return UserPage{}, err
	}
	us, err := h.S.Users.GetMany(ctx, ids)
	if err != nil {
		return UserPage{}, err
	}
	out := UserPage{Items: make([]User, len(us)), NextCursor: next}
	for i, u := range us {
		out.Items[i] = h.userOut(u)
	}
	return out, nil
}

func (h *Handlers) ListMySaves(ctx context.Context, req ListMySavesRequestObject) (ListMySavesResponseObject, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	page, err := h.videoList(ctx, social.ListSaved, p.UserID, req.Params.Cursor, req.Params.Limit)
	return ListMySaves200JSONResponse(page), err
}

func (h *Handlers) ListMyBlocks(ctx context.Context, req ListMyBlocksRequestObject) (ListMyBlocksResponseObject, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	page, err := h.userList(ctx, social.ListBlocked, p.UserID, req.Params.Cursor, req.Params.Limit)
	return ListMyBlocks200JSONResponse(page), err
}

func (h *Handlers) ListUserLikes(ctx context.Context, req ListUserLikesRequestObject) (ListUserLikesResponseObject, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := h.S.Users.Get(ctx, req.UserId); err != nil {
		return nil, err
	}
	if p.UserID != req.UserId {
		s, err := h.S.Users.SettingsOf(ctx, req.UserId)
		if err != nil {
			return nil, err
		}
		hide, err := h.outOfSight(ctx, req.UserId)
		if err != nil {
			return nil, err
		}
		if hide || !s.Privacy.LikedVideosPublic {
			return ListUserLikes200JSONResponse{Items: []Video{}}, nil
		}
	}
	page, err := h.videoList(ctx, social.ListLiked, req.UserId, req.Params.Cursor, req.Params.Limit)
	return ListUserLikes200JSONResponse(page), err
}

func (h *Handlers) peopleOf(ctx context.Context, kind social.ListKind, user uuid.UUID, cursor *string, limit *int) (UserPage, error) {
	if _, err := h.S.Users.Get(ctx, user); err != nil {
		return UserPage{}, err
	}
	if hide, err := h.outOfSight(ctx, user); err != nil || hide {
		return UserPage{Items: []User{}}, err
	}
	return h.userList(ctx, kind, user, cursor, limit)
}

func (h *Handlers) ListFollowers(ctx context.Context, req ListFollowersRequestObject) (ListFollowersResponseObject, error) {
	page, err := h.peopleOf(ctx, social.ListFollowers, req.UserId, req.Params.Cursor, req.Params.Limit)
	return ListFollowers200JSONResponse(page), err
}

func (h *Handlers) ListFollowing(ctx context.Context, req ListFollowingRequestObject) (ListFollowingResponseObject, error) {
	page, err := h.peopleOf(ctx, social.ListFollowing, req.UserId, req.Params.Cursor, req.Params.Limit)
	return ListFollowing200JSONResponse(page), err
}

// Requests to follow a private account, and who follows you (ADR 0063).

func (h *Handlers) ListFollowRequests(ctx context.Context, req ListFollowRequestsRequestObject) (ListFollowRequestsResponseObject, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	page, err := h.userList(ctx, social.ListRequests, p.UserID, req.Params.Cursor, req.Params.Limit)
	return ListFollowRequests200JSONResponse(page), err
}

func (h *Handlers) AcceptFollowRequest(ctx context.Context, req AcceptFollowRequestRequestObject) (AcceptFollowRequestResponseObject, error) {
	if err := h.S.Social.AnswerFollow(ctx, req.UserId, true); err != nil {
		return nil, err
	}
	return AcceptFollowRequest204Response{}, nil
}

func (h *Handlers) DeclineFollowRequest(ctx context.Context, req DeclineFollowRequestRequestObject) (DeclineFollowRequestResponseObject, error) {
	if err := h.S.Social.AnswerFollow(ctx, req.UserId, false); err != nil {
		return nil, err
	}
	return DeclineFollowRequest204Response{}, nil
}

func (h *Handlers) RemoveFollower(ctx context.Context, req RemoveFollowerRequestObject) (RemoveFollowerResponseObject, error) {
	if err := h.S.Social.RemoveFollower(ctx, req.UserId); err != nil {
		return nil, err
	}
	return RemoveFollower204Response{}, nil
}
