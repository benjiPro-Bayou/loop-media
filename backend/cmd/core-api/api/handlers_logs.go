package api

import (
	"context"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/internal/admin"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// Logs (ADR 0025): the admin portal's log search over Loki.

// logCursorID fills the cursor's id: log pages are keyed by time alone.
var logCursorID = uuid.NewSHA1(uuid.NameSpaceURL, []byte("loop:admin-logs"))

func (h *Handlers) SearchLogs(ctx context.Context, req SearchLogsRequestObject) (SearchLogsResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	p := req.Params
	q := admin.LogQuery{Limit: httpx.PageSize(p.Limit)}
	if p.Service != nil {
		q.Services = *p.Service
	}
	if p.Level != nil {
		q.Level = string(*p.Level)
	}
	if p.Contains != nil {
		q.Contains = *p.Contains
	}
	if p.Excludes != nil {
		q.Excludes = *p.Excludes
	}
	if p.TraceId != nil {
		q.TraceID = *p.TraceId
	}
	if p.Start != nil {
		q.Start = *p.Start
	}
	if p.End != nil {
		q.End = *p.End
	}
	if after != nil {
		q.Before = &after.At
	}
	page, err := h.S.Logs.Search(ctx, q)
	if err != nil {
		return nil, err
	}
	out := SearchLogs200JSONResponse{Items: make([]LogLine, len(page.Items)), Volume: make([]LogBucket, len(page.Volume)), Total: page.Total}
	for i, l := range page.Items {
		out.Items[i] = LogLine{At: l.At, Service: l.Service, Level: LogLineLevel(l.Level), Message: l.Message, TraceId: l.TraceID, Raw: l.Raw}
	}
	for i, b := range page.Volume {
		out.Volume[i] = LogBucket{At: b.At, Count: b.Count}
	}
	if page.NextBefore != nil {
		c := httpx.EncodeCursor(httpx.Cursor{At: *page.NextBefore, ID: logCursorID})
		out.NextCursor = &c
	}
	return out, nil
}

func (h *Handlers) ListLogServices(ctx context.Context, _ ListLogServicesRequestObject) (ListLogServicesResponseObject, error) {
	s, err := h.S.Logs.Services(ctx)
	if err != nil {
		return nil, err
	}
	if s == nil {
		s = []string{}
	}
	return ListLogServices200JSONResponse{Items: s}, nil
}
