package api

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/internal/moderation"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// Appeals (ADR 0023): the creator's account status and appeals, and the
// moderators' second review.

func appealOut(a moderation.Appeal) Appeal {
	return Appeal{Id: a.ID, AppellantId: a.AppellantID, TargetType: AppealTargetType(a.TargetType), TargetId: a.TargetID,
		OriginalAction: AppealOriginalAction(a.OriginalAction), OriginalReason: a.OriginalReason, Statement: a.Statement,
		Status: AppealStatus(a.Status), DecisionNote: a.DecisionNote, CreatedAt: a.CreatedAt, DecidedAt: a.DecidedAt}
}

func (h *Handlers) GetAccountStatus(ctx context.Context, _ GetAccountStatusRequestObject) (GetAccountStatusResponseObject, error) {
	st, err := h.S.Moderation.MyStatus(ctx)
	if err != nil {
		return nil, err
	}
	out := GetAccountStatus200JSONResponse{Standing: standingOut(st.Standing), Strikes: st.Strikes,
		RemovedVideos: make([]RemovedVideo, len(st.Removed)), Appeals: make([]Appeal, len(st.Appeals))}
	for i, r := range st.Removed {
		caption := ""
		if v, err := h.S.Content.Get(ctx, r.VideoID); err == nil { // the caller's own video
			caption = v.Caption
		}
		out.RemovedVideos[i] = RemovedVideo{VideoId: r.VideoID, Caption: caption, Reason: r.Reason, RemovedAt: r.RemovedAt}
	}
	for i, a := range st.Appeals {
		out.Appeals[i] = appealOut(a)
	}
	return out, nil
}

func (h *Handlers) FileAppeal(ctx context.Context, req FileAppealRequestObject) (FileAppealResponseObject, error) {
	video := uuid.Nil
	if req.Body.VideoId != nil {
		video = *req.Body.VideoId
	}
	a, created, err := h.S.Moderation.FileAppeal(ctx, string(req.Body.TargetType), video, req.Body.Statement)
	if err != nil {
		return nil, err
	}
	if created {
		return FileAppeal201JSONResponse(appealOut(a)), nil
	}
	return FileAppeal200JSONResponse(appealOut(a)), nil
}

func (h *Handlers) ListAppeals(ctx context.Context, req ListAppealsRequestObject) (ListAppealsResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	status := moderation.AppealPending
	if req.Params.Status != nil {
		status = string(*req.Params.Status)
	}
	mine := req.Params.Mine != nil && *req.Params.Mine
	page, err := h.S.Moderation.AppealQueue(ctx, status, mine, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	out := ListAppeals200JSONResponse{Items: make([]Appeal, len(page.Items)), NextCursor: page.NextCursor}
	for i, a := range page.Items {
		out.Items[i] = appealOut(a)
	}
	return out, nil
}

func (h *Handlers) GetAppealStats(ctx context.Context, _ GetAppealStatsRequestObject) (GetAppealStatsResponseObject, error) {
	st, err := h.S.Moderation.AppealStats(ctx, time.Now())
	if err != nil {
		return nil, err
	}
	out := GetAppealStats200JSONResponse{Pending: st.Pending, Escalated: st.Escalated, Decided30d: st.Decided30d, Overturned30d: st.Overturned30d}
	if st.MedianToDecision30d != nil {
		m := int(st.MedianToDecision30d.Round(time.Minute) / time.Minute)
		out.MedianMinutesToDecision30d = &m
	}
	return out, nil
}

func (h *Handlers) GetAppeal(ctx context.Context, req GetAppealRequestObject) (GetAppealResponseObject, error) {
	c, err := h.S.Moderation.GetAppeal(ctx, req.AppealId)
	if err != nil {
		return nil, err
	}
	return GetAppeal200JSONResponse{Appeal: appealOut(c.Appeal), PreviousAppeals: c.PreviousAppeals, Standing: standingOut(c.Standing), Strikes: c.Strikes}, nil
}

func (h *Handlers) DecideAppeal(ctx context.Context, req DecideAppealRequestObject) (DecideAppealResponseObject, error) {
	a, err := h.S.Moderation.DecideAppeal(ctx, req.AppealId, string(req.Body.Outcome), req.Body.Note)
	if err != nil {
		return nil, err
	}
	return DecideAppeal200JSONResponse(appealOut(a)), nil
}

func safetyCaseOut(c moderation.SafetyCase) SafetyCase {
	return SafetyCase{Id: c.ID, VideoId: c.VideoID, CreatorId: c.CreatorID, Source: c.Source, Kind: SafetyCaseKind(c.Kind), Distance: c.Distance,
		FrameMs: int(c.FrameMS), Status: SafetyCaseStatus(c.Status), Hotline: c.Hotline, Reference: c.Reference, Note: c.Note,
		DecidedBy: c.DecidedBy, CreatedAt: c.CreatedAt, DecidedAt: c.DecidedAt}
}

func (h *Handlers) ListSafetyCases(ctx context.Context, req ListSafetyCasesRequestObject) (ListSafetyCasesResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	status := ""
	if req.Params.Status != nil {
		status = string(*req.Params.Status)
	}
	page, err := h.S.Moderation.SafetyCases(ctx, status, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	out := ListSafetyCases200JSONResponse{Items: make([]SafetyCase, len(page.Items)), NextCursor: page.NextCursor}
	for i, c := range page.Items {
		out.Items[i] = safetyCaseOut(c)
	}
	return out, nil
}

func (h *Handlers) DecideSafetyCase(ctx context.Context, req DecideSafetyCaseRequestObject) (DecideSafetyCaseResponseObject, error) {
	d := moderation.SafetyDecision{Status: string(req.Body.Status)}
	if req.Body.Hotline != nil {
		d.Hotline = *req.Body.Hotline
	}
	if req.Body.Reference != nil {
		d.Reference = *req.Body.Reference
	}
	if req.Body.Note != nil {
		d.Note = *req.Body.Note
	}
	c, err := h.S.Moderation.DecideSafetyCase(ctx, req.CaseId, d)
	if err != nil {
		return nil, err
	}
	return DecideSafetyCase200JSONResponse(safetyCaseOut(c)), nil
}
