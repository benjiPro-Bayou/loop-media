package api

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
	"github.com/benjipro-bayou/loop-media/backend/internal/social"
)

// Comments, replies, likes, pins (ADR 0059) and gifts for them (ADR 0060).

func commentOut(c social.Comment) Comment {
	return Comment{Id: c.ID, VideoId: c.VideoID, AuthorId: c.AuthorID, ParentId: c.ParentID, Body: c.Body, CreatedAt: c.CreatedAt, EditedAt: c.EditedAt,
		LikesCount: c.Likes, RepliesCount: c.Replies, Liked: c.Liked, Pinned: c.Pinned}
}

// commentsOut adds each comment's gifts, which the coins module keeps.
func (h *Handlers) commentsOut(ctx context.Context, cs ...social.Comment) ([]Comment, error) {
	ids := make([]uuid.UUID, len(cs))
	for i, c := range cs {
		ids[i] = c.ID
	}
	gifts, err := h.S.Coins.CommentGifts(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]Comment, len(cs))
	for i, c := range cs {
		out[i] = commentOut(c)
		if g, ok := gifts[c.ID]; ok {
			out[i].Gifts = &CommentGifts{Count: g.Count, Coins: g.Coins, Name: g.Name, Icon: g.Icon}
		}
	}
	return out, nil
}

func (h *Handlers) ListComments(ctx context.Context, req ListCommentsRequestObject) (ListCommentsResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	sort := social.SortOldest
	if req.Params.Sort != nil {
		sort = social.CommentSort(*req.Params.Sort)
	}
	page, err := h.S.Social.ListComments(ctx, req.VideoId, sort, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	items, err := h.commentsOut(ctx, page.Items...)
	if err != nil {
		return nil, err
	}
	return ListComments200JSONResponse{Items: items, NextCursor: page.NextCursor}, nil
}

func (h *Handlers) CreateComment(ctx context.Context, req CreateCommentRequestObject) (CreateCommentResponseObject, error) {
	c, err := h.S.Social.CreateComment(ctx, req.VideoId, req.Body.ParentId, req.Body.Body)
	if err != nil {
		return nil, err
	}
	return CreateComment201JSONResponse(commentOut(c)), nil
}

func (h *Handlers) ListReplies(ctx context.Context, req ListRepliesRequestObject) (ListRepliesResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	page, err := h.S.Social.ListReplies(ctx, req.CommentId, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	items, err := h.commentsOut(ctx, page.Items...)
	if err != nil {
		return nil, err
	}
	return ListReplies200JSONResponse{Items: items, NextCursor: page.NextCursor}, nil
}

func (h *Handlers) GetComment(ctx context.Context, req GetCommentRequestObject) (GetCommentResponseObject, error) {
	c, _, err := h.S.Social.Comment(ctx, req.CommentId)
	if err != nil {
		return nil, err
	}
	out, err := h.commentsOut(ctx, c)
	if err != nil {
		return nil, err
	}
	return GetComment200JSONResponse(out[0]), nil
}

func (h *Handlers) EditComment(ctx context.Context, req EditCommentRequestObject) (EditCommentResponseObject, error) {
	c, err := h.S.Social.EditComment(ctx, req.CommentId, req.Body.Body)
	if err != nil {
		return nil, err
	}
	out, err := h.commentsOut(ctx, c)
	if err != nil {
		return nil, err
	}
	return EditComment200JSONResponse(out[0]), nil
}

func (h *Handlers) DeleteComment(ctx context.Context, req DeleteCommentRequestObject) (DeleteCommentResponseObject, error) {
	if err := h.S.Social.DeleteComment(ctx, req.CommentId); err != nil {
		return nil, err
	}
	return DeleteComment204Response{}, nil
}

func (h *Handlers) LikeComment(ctx context.Context, req LikeCommentRequestObject) (LikeCommentResponseObject, error) {
	if err := h.S.Social.SetCommentLike(ctx, req.CommentId, true); err != nil {
		return nil, err
	}
	return LikeComment204Response{}, nil
}

func (h *Handlers) UnlikeComment(ctx context.Context, req UnlikeCommentRequestObject) (UnlikeCommentResponseObject, error) {
	if err := h.S.Social.SetCommentLike(ctx, req.CommentId, false); err != nil {
		return nil, err
	}
	return UnlikeComment204Response{}, nil
}

func (h *Handlers) PinComment(ctx context.Context, req PinCommentRequestObject) (PinCommentResponseObject, error) {
	if err := h.S.Social.SetCommentPin(ctx, req.CommentId, true); err != nil {
		return nil, err
	}
	return PinComment204Response{}, nil
}

func (h *Handlers) UnpinComment(ctx context.Context, req UnpinCommentRequestObject) (UnpinCommentResponseObject, error) {
	if err := h.S.Social.SetCommentPin(ctx, req.CommentId, false); err != nil {
		return nil, err
	}
	return UnpinComment204Response{}, nil
}

func (h *Handlers) GiftComment(ctx context.Context, req GiftCommentRequestObject) (GiftCommentResponseObject, error) {
	g, err := h.S.Coins.GiftComment(ctx, req.CommentId, req.Body.GiftId, req.Body.Count)
	if err != nil {
		return nil, err
	}
	return GiftComment201JSONResponse{Id: g.ID, CommentId: req.CommentId, GiftId: g.GiftID, Count: g.Count, Coins: g.Coins, Balance: g.Balance, CreatedAt: g.CreatedAt}, nil
}

func (h *Handlers) GetCommentForReview(ctx context.Context, req GetCommentForReviewRequestObject) (GetCommentForReviewResponseObject, error) {
	c, err := h.S.Moderation.Comment(ctx, req.CommentId)
	if err != nil {
		return nil, err
	}
	out := GetCommentForReview200JSONResponse{Id: c.ID, VideoId: c.VideoID, AuthorId: c.AuthorID, Body: c.Body, CreatedAt: c.CreatedAt,
		EditedAt: c.EditedAt, DeletedAt: c.DeletedAt}
	out.Earlier = make([]struct {
		Body       string    `json:"body"`
		ReplacedAt time.Time `json:"replaced_at"`
	}, len(c.Earlier))
	for i, v := range c.Earlier {
		out.Earlier[i].Body, out.Earlier[i].ReplacedAt = v.Body, v.ReplacedAt
	}
	return out, nil
}
