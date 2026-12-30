package api

import (
	"context"

	"github.com/benjipro-bayou/loop-media/backend/internal/moderation"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// Profiles, follows, blocks, likes and saves.

func (h *Handlers) GetUserProfile(ctx context.Context, req GetUserProfileRequestObject) (GetUserProfileResponseObject, error) {
	u, err := h.S.Users.Get(ctx, req.UserId)
	if err != nil {
		return nil, err
	}
	st, err := h.S.Social.ProfileStats(ctx, req.UserId)
	if err != nil {
		return nil, err
	}
	private, err := h.S.Users.Private(ctx, req.UserId)
	if err != nil {
		return nil, err
	}
	return GetUserProfile200JSONResponse{Id: u.ID, Handle: u.Handle, DisplayName: u.DisplayName, CreatedAt: u.CreatedAt, PrivateAccount: &private,
		FollowersCount: st.Followers, FollowingCount: st.Following, LikesCount: st.Likes,
		ViewerFollows: st.ViewerFollows, ViewerBlocks: st.ViewerBlocks, ViewerRequested: &st.ViewerRequested, ViewerNotified: &st.ViewerNotified, Bio: &u.Bio, Link: h.userOut(u).Link, PhotoUrl: h.photoURL(u)}, nil
}

func (h *Handlers) ListUserVideos(ctx context.Context, req ListUserVideosRequestObject) (ListUserVideosResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	if _, err := h.S.Users.Get(ctx, req.UserId); err != nil {
		return nil, err
	}
	if hide, err := h.hidden(ctx, req.UserId); err != nil || hide {
		return ListUserVideos200JSONResponse{Items: []Video{}}, err
	}
	page, err := h.S.Content.ListByCreator(ctx, req.UserId, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	items := make([]Video, len(page.Items))
	for i, v := range page.Items {
		items[i] = h.videoOut(v)
	}
	return ListUserVideos200JSONResponse{Items: items, NextCursor: page.NextCursor}, nil
}

func (h *Handlers) FollowUser(ctx context.Context, req FollowUserRequestObject) (FollowUserResponseObject, error) {
	requested, err := h.S.Social.SetFollow(ctx, req.UserId, true)
	if err != nil {
		return nil, err
	}
	if requested {
		return FollowUser202Response{}, nil
	}
	return FollowUser204Response{}, nil
}

func (h *Handlers) UnfollowUser(ctx context.Context, req UnfollowUserRequestObject) (UnfollowUserResponseObject, error) {
	if _, err := h.S.Social.SetFollow(ctx, req.UserId, false); err != nil {
		return nil, err
	}
	return UnfollowUser204Response{}, nil
}

func (h *Handlers) BlockUser(ctx context.Context, req BlockUserRequestObject) (BlockUserResponseObject, error) {
	if err := h.S.Social.SetBlock(ctx, req.UserId, true); err != nil {
		return nil, err
	}
	return BlockUser204Response{}, nil
}

func (h *Handlers) UnblockUser(ctx context.Context, req UnblockUserRequestObject) (UnblockUserResponseObject, error) {
	if err := h.S.Social.SetBlock(ctx, req.UserId, false); err != nil {
		return nil, err
	}
	return UnblockUser204Response{}, nil
}

func (h *Handlers) LikeVideo(ctx context.Context, req LikeVideoRequestObject) (LikeVideoResponseObject, error) {
	if err := h.S.Social.SetLike(ctx, req.VideoId, true); err != nil {
		return nil, err
	}
	return LikeVideo204Response{}, nil
}

func (h *Handlers) UnlikeVideo(ctx context.Context, req UnlikeVideoRequestObject) (UnlikeVideoResponseObject, error) {
	if err := h.S.Social.SetLike(ctx, req.VideoId, false); err != nil {
		return nil, err
	}
	return UnlikeVideo204Response{}, nil
}

func (h *Handlers) SaveVideo(ctx context.Context, req SaveVideoRequestObject) (SaveVideoResponseObject, error) {
	if err := h.S.Social.SetSave(ctx, req.VideoId, true); err != nil {
		return nil, err
	}
	return SaveVideo204Response{}, nil
}

func (h *Handlers) UnsaveVideo(ctx context.Context, req UnsaveVideoRequestObject) (UnsaveVideoResponseObject, error) {
	if err := h.S.Social.SetSave(ctx, req.VideoId, false); err != nil {
		return nil, err
	}
	return UnsaveVideo204Response{}, nil
}

func (h *Handlers) GetVideoStats(ctx context.Context, req GetVideoStatsRequestObject) (GetVideoStatsResponseObject, error) {
	st, err := h.S.Social.VideoStats(ctx, req.VideoId)
	if err != nil {
		return nil, err
	}
	return GetVideoStats200JSONResponse{LikesCount: st.Likes, CommentsCount: st.Comments, SavesCount: st.Saves,
		Liked: st.Liked, Saved: st.Saved, RepostsCount: &st.Reposts, Reposted: &st.Reposted}, nil
}

// Reports and moderation.

func reportOut(r moderation.Report) Report {
	return Report{Id: r.ID, TargetType: ReportTargetType(r.TargetType), TargetId: r.TargetID, Reason: r.Reason,
		SubReason: r.SubReason, Details: r.Details, AtMs: r.AtMs, Status: ReportStatus(r.Status),
		DecisionNote: r.DecisionNote, CreatedAt: r.CreatedAt, DecidedAt: r.DecidedAt}
}

func moderationReportOut(r moderation.Report) ModerationReport {
	o := reportOut(r)
	return ModerationReport{Id: o.Id, ReporterId: r.ReporterID, TargetType: o.TargetType, TargetId: o.TargetId,
		Reason: o.Reason, SubReason: o.SubReason, Details: o.Details, AtMs: o.AtMs, Status: o.Status,
		DecisionNote: o.DecisionNote, CreatedAt: o.CreatedAt, DecidedAt: o.DecidedAt}
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

func (h *Handlers) CreateReport(ctx context.Context, req CreateReportRequestObject) (CreateReportResponseObject, error) {
	b := req.Body
	r, err := h.S.Moderation.Create(ctx, moderation.NewReport{
		TargetType: string(b.TargetType), TargetID: b.TargetId, Reason: b.Reason,
		SubReason: deref(b.SubReason), Details: deref(b.Details), AtMs: b.AtMs, Block: deref(b.Block),
	})
	if err != nil {
		return nil, err
	}
	return CreateReport201JSONResponse(reportOut(r)), nil
}

func (h *Handlers) ListMyReports(ctx context.Context, req ListMyReportsRequestObject) (ListMyReportsResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	page, err := h.S.Moderation.Mine(ctx, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	items := make([]Report, len(page.Items))
	for i, r := range page.Items {
		items[i] = reportOut(r)
	}
	return ListMyReports200JSONResponse{Items: items, NextCursor: page.NextCursor}, nil
}

func (h *Handlers) ListReportQueue(ctx context.Context, req ListReportQueueRequestObject) (ListReportQueueResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	status := moderation.StatusOpen
	if req.Params.Status != nil {
		status = string(*req.Params.Status)
	}
	page, err := h.S.Moderation.Queue(ctx, status, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	items := make([]ModerationReport, len(page.Items))
	for i, r := range page.Items {
		items[i] = moderationReportOut(r)
	}
	return ListReportQueue200JSONResponse{Items: items, NextCursor: page.NextCursor}, nil
}

func (h *Handlers) DecideReport(ctx context.Context, req DecideReportRequestObject) (DecideReportResponseObject, error) {
	r, err := h.S.Moderation.Decide(ctx, req.ReportId, string(req.Body.Status), deref(req.Body.Note))
	if err != nil {
		return nil, err
	}
	return DecideReport200JSONResponse(moderationReportOut(r)), nil
}
