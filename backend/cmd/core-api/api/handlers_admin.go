package api

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/internal/audit"
	"github.com/benjipro-bayou/loop-media/backend/internal/moderation"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// Trust and Safety review and the audit trail (admin portal).

func (h *Handlers) GetModerationReport(ctx context.Context, req GetModerationReportRequestObject) (GetModerationReportResponseObject, error) {
	r, err := h.S.Moderation.Get(ctx, req.ReportId)
	if err != nil {
		return nil, err
	}
	return GetModerationReport200JSONResponse(moderationReportOut(r)), nil
}

func (h *Handlers) ListTargetReports(ctx context.Context, req ListTargetReportsRequestObject) (ListTargetReportsResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	page, err := h.S.Moderation.ForTarget(ctx, req.TargetId, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	items := make([]ModerationReport, len(page.Items))
	for i, r := range page.Items {
		items[i] = moderationReportOut(r)
	}
	return ListTargetReports200JSONResponse{Items: items, NextCursor: page.NextCursor}, nil
}

func (h *Handlers) GetModerationStats(ctx context.Context, _ GetModerationStatsRequestObject) (GetModerationStatsResponseObject, error) {
	st, err := h.S.Moderation.Stats(ctx, time.Now())
	if err != nil {
		return nil, err
	}
	out := GetModerationStats200JSONResponse{
		Open: int(st.Open), BreachingSla: int(st.BreachingSLA), SlaMinutes: int(moderation.SLA / time.Minute),
		Received24h: int(st.Received24h), Decided24h: int(st.Decided24h),
	}
	if st.MedianToDecision24h != nil {
		m := int(st.MedianToDecision24h.Round(time.Minute) / time.Minute)
		out.MedianMinutesToDecision24h = &m
	}
	out.OpenByReason = make([]struct {
		Count  int    `json:"count"`
		Reason string `json:"reason"`
	}, len(st.OpenByReason))
	for i, r := range st.OpenByReason {
		out.OpenByReason[i].Count, out.OpenByReason[i].Reason = int(r.Count), r.Reason
	}
	out.Hourly = make([]struct {
		Decided  int       `json:"decided"`
		Hour     time.Time `json:"hour"`
		Received int       `json:"received"`
	}, len(st.Hourly))
	for i, x := range st.Hourly {
		out.Hourly[i].Hour, out.Hourly[i].Received, out.Hourly[i].Decided = x.Hour, int(x.Received), int(x.Decided)
	}
	return out, nil
}

func (h *Handlers) ListAuditEvents(ctx context.Context, req ListAuditEventsRequestObject) (ListAuditEventsResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	f := audit.Filter{Action: deref(req.Params.Action)}
	if req.Params.SubjectId != nil {
		f.SubjectID = uuid.UUID(*req.Params.SubjectId)
	}
	page, err := h.S.Audit.List(ctx, f, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	items := make([]AuditEvent, len(page.Items))
	for i, e := range page.Items {
		items[i] = AuditEvent{Seq: e.Seq, Id: e.ID, OccurredAt: e.OccurredAt, ActorId: e.ActorID, Action: e.Action,
			SubjectType: e.SubjectType, SubjectId: e.SubjectID, Details: e.Details, Hash: e.Hash}
	}
	return ListAuditEvents200JSONResponse{Items: items, NextCursor: page.NextCursor}, nil
}
