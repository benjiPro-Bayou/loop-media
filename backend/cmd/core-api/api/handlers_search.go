package api

import (
	"context"

	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

func (h *Handlers) SearchUsers(ctx context.Context, req SearchUsersRequestObject) (SearchUsersResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	if limited, err := h.searchLimited(ctx); err != nil || limited {
		return SearchUsers200JSONResponse{Items: []User{}}, err
	}
	page, err := h.S.Search.Users(ctx, req.Params.Q, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	items := make([]User, len(page.Items))
	for i, u := range page.Items {
		items[i] = h.userOut(u)
	}
	return SearchUsers200JSONResponse{Items: items, NextCursor: page.NextCursor}, nil
}

func (h *Handlers) SearchVideos(ctx context.Context, req SearchVideosRequestObject) (SearchVideosResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	page, err := h.S.Search.Videos(ctx, req.Params.Q, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	items := make([]Video, len(page.Items))
	for i, v := range page.Items {
		items[i] = h.videoOut(v)
	}
	return SearchVideos200JSONResponse{Items: items, NextCursor: page.NextCursor}, nil
}
