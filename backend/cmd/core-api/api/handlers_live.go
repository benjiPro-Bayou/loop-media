package api

import (
	"context"
	"time"

	"github.com/benjipro-bayou/loop-media/backend/internal/live"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// LIVE streams (ADR 0020).

func liveStreamOut(s live.Stream) LiveStream {
	out := LiveStream{Id: s.ID, CreatorId: s.CreatorID, Title: s.Title, Topic: s.Topic, Status: LiveStreamStatus(s.Status), CreatedAt: s.CreatedAt,
		StartedAt: s.StartedAt, EndedAt: s.EndedAt, StopReason: s.StopReason, Viewers: s.Viewers, PeakViewers: s.PeakViewers, FollowersOnly: s.FollowersOnly}
	if s.Reconnecting {
		out.Reconnecting = &s.Reconnecting
	}
	if s.HLSURL != "" {
		out.Playback = &LivePlayback{HlsUrl: s.HLSURL}
	}
	return out
}

func liveStreamPage(p httpx.Page[live.Stream]) LiveStreamPage {
	items := make([]LiveStream, len(p.Items))
	for i, s := range p.Items {
		items[i] = liveStreamOut(s)
	}
	return LiveStreamPage{Items: items, NextCursor: p.NextCursor}
}

func liveChatOut(m live.ChatMessage) LiveChatMessage {
	out := LiveChatMessage{Id: m.ID, StreamId: m.StreamID, AuthorId: m.AuthorID, Body: m.Body, CreatedAt: m.CreatedAt}
	if g := m.Gift; g != nil {
		out.Gift = &ChatGift{Id: g.ID, Name: g.Name, Icon: g.Icon, Coins: g.Coins, Count: g.Count}
	}
	return out
}

func (h *Handlers) ListLiveStreams(ctx context.Context, req ListLiveStreamsRequestObject) (ListLiveStreamsResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	p, err := h.S.Live.Live(ctx, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	return ListLiveStreams200JSONResponse(liveStreamPage(p)), nil
}

func (h *Handlers) ListMyLiveStreams(ctx context.Context, req ListMyLiveStreamsRequestObject) (ListMyLiveStreamsResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	p, err := h.S.Live.Mine(ctx, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	return ListMyLiveStreams200JSONResponse(liveStreamPage(p)), nil
}

func (h *Handlers) CreateLiveStream(ctx context.Context, req CreateLiveStreamRequestObject) (CreateLiveStreamResponseObject, error) {
	topic := ""
	if req.Body.Topic != nil {
		topic = *req.Body.Topic
	}
	s, err := h.S.Live.Create(ctx, req.Body.Title, topic, req.Body.FollowersOnly != nil && *req.Body.FollowersOnly)
	if err != nil {
		return nil, err
	}
	return CreateLiveStream201JSONResponse{Stream: liveStreamOut(s.Stream), IngestUrl: s.IngestURL, StreamKey: s.StreamKey}, nil
}

func (h *Handlers) GetLiveStream(ctx context.Context, req GetLiveStreamRequestObject) (GetLiveStreamResponseObject, error) {
	s, err := h.S.Live.Get(ctx, req.StreamId)
	if err != nil {
		return nil, err
	}
	return GetLiveStream200JSONResponse(liveStreamOut(s)), nil
}

func (h *Handlers) EndLiveStream(ctx context.Context, req EndLiveStreamRequestObject) (EndLiveStreamResponseObject, error) {
	s, err := h.S.Live.End(ctx, req.StreamId)
	if err != nil {
		return nil, err
	}
	return EndLiveStream200JSONResponse(liveStreamOut(s)), nil
}

func (h *Handlers) WatchLiveStream(ctx context.Context, req WatchLiveStreamRequestObject) (WatchLiveStreamResponseObject, error) {
	s, err := h.S.Live.Watch(ctx, req.StreamId)
	if err != nil {
		return nil, err
	}
	return WatchLiveStream200JSONResponse(liveStreamOut(s)), nil
}

func (h *Handlers) ListLiveChat(ctx context.Context, req ListLiveChatRequestObject) (ListLiveChatResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	p, err := h.S.Live.Chat(ctx, req.StreamId, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	items := make([]LiveChatMessage, len(p.Items))
	for i, m := range p.Items {
		items[i] = liveChatOut(m)
	}
	return ListLiveChat200JSONResponse{Items: items, NextCursor: p.Next}, nil
}

func (h *Handlers) SendLiveChat(ctx context.Context, req SendLiveChatRequestObject) (SendLiveChatResponseObject, error) {
	m, err := h.S.Live.Say(ctx, req.StreamId, req.Body.Body)
	if err != nil {
		return nil, err
	}
	return SendLiveChat201JSONResponse(liveChatOut(m)), nil
}

func (h *Handlers) StopLiveStream(ctx context.Context, req StopLiveStreamRequestObject) (StopLiveStreamResponseObject, error) {
	s, err := h.S.Live.Stop(ctx, req.StreamId, req.Body.Reason)
	if err != nil {
		return nil, err
	}
	return StopLiveStream200JSONResponse(liveStreamOut(s)), nil
}

func (h *Handlers) GetLiveMonitor(ctx context.Context, _ GetLiveMonitorRequestObject) (GetLiveMonitorResponseObject, error) {
	m, err := h.S.Live.Monitor(ctx, time.Now())
	if err != nil {
		return nil, err
	}
	out := GetLiveMonitor200JSONResponse{Live: m.Live, StoppedLastHour: m.StoppedLastHour, RecentStops: make([]LiveStream, 0, len(m.RecentStops))}
	for _, s := range m.RecentStops {
		out.RecentStops = append(out.RecentStops, liveStreamOut(s))
	}
	return out, nil
}

func (h *Handlers) GetLiveEligibility(ctx context.Context, _ GetLiveEligibilityRequestObject) (GetLiveEligibilityResponseObject, error) {
	e, err := h.S.Live.Eligibility(ctx)
	if err != nil {
		return nil, err
	}
	reasons := make([]LiveEligibilityReasons, len(e.Reasons))
	for i, r := range e.Reasons {
		reasons[i] = LiveEligibilityReasons(r)
	}
	return GetLiveEligibility200JSONResponse{Eligible: e.Eligible, Reasons: reasons}, nil
}
