package api

import (
	"context"
	"unicode/utf8"

	"github.com/benjipro-bayou/loop-media/backend/internal/admin"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// Dead letters (ADR 0027): events a consumer gave up on.

// maxPayloadRunes caps the event body shown in the admin portal.
const maxPayloadRunes = 4096

func deadLetterOut(x admin.DeadLetter) DeadLetter {
	payload, cut := string(x.Payload), false
	if utf8.RuneCountInString(payload) > maxPayloadRunes {
		payload, cut = string([]rune(payload)[:maxPayloadRunes]), true
	}
	return DeadLetter{
		Id: x.ID, Consumer: x.Consumer, Subject: x.Subject, EventId: x.EventID,
		Payload: payload, PayloadTruncated: cut, Error: x.Error,
		Deliveries: int32(min(x.Deliveries, 1<<30)), Failures: int32(min(x.Failures, 1<<30)), // #nosec G115 -- clamped
		FirstFailedAt: x.FirstFailedAt, LastFailedAt: x.LastFailedAt,
		Status: DeadLetterStatus(x.Status), ResolvedBy: x.ResolvedBy, ResolvedAt: x.ResolvedAt,
	}
}

func (h *Handlers) ListDeadLetters(ctx context.Context, req ListDeadLettersRequestObject) (ListDeadLettersResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	f := admin.DeadLetterFilter{Status: admin.DeadLetterOpen, After: after, Limit: httpx.PageSize(req.Params.Limit)}
	if req.Params.Status != nil {
		f.Status = string(*req.Params.Status)
	}
	if req.Params.Consumer != nil {
		f.Consumer = *req.Params.Consumer
	}
	page, err := h.S.DeadLetters.List(ctx, f)
	if err != nil {
		return nil, err
	}
	out := ListDeadLetters200JSONResponse{Items: make([]DeadLetter, len(page.Items)), NextCursor: page.NextCursor}
	for i, x := range page.Items {
		out.Items[i] = deadLetterOut(x)
	}
	return out, nil
}

func (h *Handlers) ReplayDeadLetter(ctx context.Context, req ReplayDeadLetterRequestObject) (ReplayDeadLetterResponseObject, error) {
	x, err := h.S.DeadLetters.Replay(ctx, req.DeadLetterId)
	if err != nil {
		return nil, err
	}
	return ReplayDeadLetter200JSONResponse(deadLetterOut(x)), nil
}

func (h *Handlers) DismissDeadLetter(ctx context.Context, req DismissDeadLetterRequestObject) (DismissDeadLetterResponseObject, error) {
	x, err := h.S.DeadLetters.Dismiss(ctx, req.DeadLetterId)
	if err != nil {
		return nil, err
	}
	return DismissDeadLetter200JSONResponse(deadLetterOut(x)), nil
}
