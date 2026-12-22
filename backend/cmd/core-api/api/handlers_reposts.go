package api

import (
	"context"

	"github.com/benjipro-bayou/loop-media/backend/internal/social"
)

// Reposts, post notifications and suggested accounts (ADR 0067).

func (h *Handlers) RepostVideo(ctx context.Context, req RepostVideoRequestObject) (RepostVideoResponseObject, error) {
	if err := h.S.Social.SetRepost(ctx, req.VideoId, true); err != nil {
		return nil, err
	}
	return RepostVideo204Response{}, nil
}

func (h *Handlers) UnrepostVideo(ctx context.Context, req UnrepostVideoRequestObject) (UnrepostVideoResponseObject, error) {
	if err := h.S.Social.SetRepost(ctx, req.VideoId, false); err != nil {
		return nil, err
	}
	return UnrepostVideo204Response{}, nil
}

func (h *Handlers) ListUserReposts(ctx context.Context, req ListUserRepostsRequestObject) (ListUserRepostsResponseObject, error) {
	if _, err := h.S.Users.Get(ctx, req.UserId); err != nil {
		return nil, err
	}
	if hide, err := h.outOfSight(ctx, req.UserId); err != nil || hide {
		return ListUserReposts200JSONResponse{Items: []Video{}}, err
	}
	page, err := h.videoList(ctx, social.ListReposted, req.UserId, req.Params.Cursor, req.Params.Limit)
	return ListUserReposts200JSONResponse(page), err
}

func (h *Handlers) TurnOnPostNotifications(ctx context.Context, req TurnOnPostNotificationsRequestObject) (TurnOnPostNotificationsResponseObject, error) {
	if err := h.S.Social.SetPostNotifications(ctx, req.UserId, true); err != nil {
		return nil, err
	}
	return TurnOnPostNotifications204Response{}, nil
}

func (h *Handlers) TurnOffPostNotifications(ctx context.Context, req TurnOffPostNotificationsRequestObject) (TurnOffPostNotificationsResponseObject, error) {
	if err := h.S.Social.SetPostNotifications(ctx, req.UserId, false); err != nil {
		return nil, err
	}
	return TurnOffPostNotifications204Response{}, nil
}

// maxSuggested is how many accounts a profile suggests.
const maxSuggested = 20

func (h *Handlers) ListSuggestedUsers(ctx context.Context, req ListSuggestedUsersRequestObject) (ListSuggestedUsersResponseObject, error) {
	if _, err := h.S.Users.Get(ctx, req.UserId); err != nil {
		return nil, err
	}
	out := ListSuggestedUsers200JSONResponse{Items: []User{}}
	// What a private account's followers do is theirs too.
	if hide, err := h.outOfSight(ctx, req.UserId); err != nil || hide {
		return out, err
	}
	ids, err := h.S.Social.Suggested(ctx, req.UserId, 2*maxSuggested)
	if err != nil {
		return nil, err
	}
	us, err := h.S.Users.GetMany(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, u := range us {
		if len(out.Items) == maxSuggested {
			break
		}
		s, err := h.S.Users.SettingsOf(ctx, u.ID)
		if err != nil {
			return nil, err
		}
		if s.Privacy.SuggestAccount {
			out.Items = append(out.Items, h.userOut(u))
		}
	}
	return out, nil
}
