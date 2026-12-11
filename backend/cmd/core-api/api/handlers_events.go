package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
	"github.com/benjipro-bayou/loop-media/backend/internal/realtime"
)

// Live event stream (ADR 0032).

func (h *Handlers) StreamEvents(ctx context.Context, _ StreamEventsRequestObject) (StreamEventsResponseObject, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	if h.S.Events == nil {
		return nil, &httpx.Problem{Type: "about:blank", Title: "Service Unavailable", Status: http.StatusServiceUnavailable, Detail: "live events are off; poll instead"}
	}
	conn, err := h.S.Events.Open(p.UserID)
	if errors.Is(err, realtime.ErrTooMany) {
		return nil, &httpx.Problem{Type: "about:blank", Title: "Too Many Requests", Status: http.StatusTooManyRequests,
			Detail: "this account already has the most open live streams; close another app or poll"}
	}
	if err != nil {
		return nil, err
	}
	return eventStream{ctx: ctx, conn: conn, until: p.ExpiresAt}, nil
}

// eventStream writes the stream itself instead of a generated body.
type eventStream struct {
	ctx   context.Context //nolint:containedctx // the request's context, used while the response is written
	conn  *realtime.Conn
	until time.Time
}

func (e eventStream) VisitStreamEventsResponse(w http.ResponseWriter) error {
	if err := e.conn.Serve(e.ctx, w, e.until); err != nil && e.ctx.Err() == nil {
		// Headers are sent: the client sees the stream end and reconnects.
		slog.Debug("event stream ended", "err", err)
	}
	return nil
}
