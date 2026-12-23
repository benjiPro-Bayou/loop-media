package api

import (
	"context"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/internal/messages"
	"github.com/benjipro-bayou/loop-media/backend/internal/notifications"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// Activity (notifications) and direct messages.

func notificationOut(n notifications.Notification) Notification {
	return Notification{Id: n.ID, Kind: NotificationKind(n.Kind), ActorId: n.ActorID, VideoId: n.VideoID, CommentId: n.CommentID,
		ReportId: n.ReportID, TicketId: n.TicketID, AppealId: n.AppealID, Status: n.Status, Read: n.Read, CreatedAt: n.CreatedAt}
}

func (h *Handlers) ListNotifications(ctx context.Context, req ListNotificationsRequestObject) (ListNotificationsResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	page, err := h.S.Notifications.List(ctx, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	items := make([]Notification, len(page.Items))
	for i, n := range page.Items {
		items[i] = notificationOut(n)
	}
	return ListNotifications200JSONResponse{Items: items, NextCursor: page.NextCursor}, nil
}

func (h *Handlers) GetUnreadNotifications(ctx context.Context, _ GetUnreadNotificationsRequestObject) (GetUnreadNotificationsResponseObject, error) {
	n, err := h.S.Notifications.Unread(ctx)
	if err != nil {
		return nil, err
	}
	return GetUnreadNotifications200JSONResponse{Count: n}, nil
}

func (h *Handlers) MarkNotificationsRead(ctx context.Context, _ MarkNotificationsReadRequestObject) (MarkNotificationsReadResponseObject, error) {
	if err := h.S.Notifications.MarkAllRead(ctx); err != nil {
		return nil, err
	}
	return MarkNotificationsRead204Response{}, nil
}

func messageOut(m messages.Message) Message {
	return Message{Id: m.ID, ConversationId: m.ConversationID, SenderId: m.SenderID, Body: m.Body, VideoId: m.VideoID, CreatedAt: m.CreatedAt}
}

func conversationOut(c messages.Conversation) Conversation {
	out := Conversation{Id: c.ID, OtherUserId: c.OtherUserID, Unread: c.Unread, Request: c.Request, UpdatedAt: c.UpdatedAt}
	if c.LastMessage != nil {
		m := messageOut(*c.LastMessage)
		out.LastMessage = &m
	}
	return out
}

func (h *Handlers) ListConversations(ctx context.Context, req ListConversationsRequestObject) (ListConversationsResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	page, err := h.S.Messages.List(ctx, req.Params.Requests != nil && *req.Params.Requests, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	items := make([]Conversation, len(page.Items))
	for i, c := range page.Items {
		items[i] = conversationOut(c)
	}
	return ListConversations200JSONResponse{Items: items, NextCursor: page.NextCursor}, nil
}

func (h *Handlers) OpenConversation(ctx context.Context, req OpenConversationRequestObject) (OpenConversationResponseObject, error) {
	c, err := h.S.Messages.Open(ctx, req.Body.UserId)
	if err != nil {
		return nil, err
	}
	return OpenConversation200JSONResponse(conversationOut(c)), nil
}

func (h *Handlers) ListMessages(ctx context.Context, req ListMessagesRequestObject) (ListMessagesResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	page, err := h.S.Messages.Messages(ctx, req.ConversationId, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	items := make([]Message, len(page.Items))
	for i, m := range page.Items {
		items[i] = messageOut(m)
	}
	return ListMessages200JSONResponse{Items: items, NextCursor: page.NextCursor}, nil
}

func (h *Handlers) SendMessage(ctx context.Context, req SendMessageRequestObject) (SendMessageResponseObject, error) {
	if v := req.Body.VideoId; v != nil {
		// Only a video the sender may watch. Whether the other person may is
		// checked when they open it.
		if vs, err := h.S.Content.Watchable(ctx, []uuid.UUID{*v}); err != nil {
			return nil, err
		} else if len(vs) == 0 {
			return nil, httpx.Unprocessable("video-unavailable", "Video not available", "this video can’t be shared")
		} else if hide, err := h.outOfSight(ctx, vs[0].CreatorID); err != nil {
			return nil, err
		} else if hide {
			return nil, httpx.Unprocessable("video-unavailable", "Video not available", "this video can’t be shared")
		}
	}
	m, err := h.S.Messages.Send(ctx, req.ConversationId, req.Body.Body, req.Body.VideoId)
	if err != nil {
		return nil, err
	}
	return SendMessage201JSONResponse(messageOut(m)), nil
}

func (h *Handlers) MarkConversationRead(ctx context.Context, req MarkConversationReadRequestObject) (MarkConversationReadResponseObject, error) {
	if err := h.S.Messages.MarkRead(ctx, req.ConversationId); err != nil {
		return nil, err
	}
	return MarkConversationRead204Response{}, nil
}

func (h *Handlers) AcceptConversation(ctx context.Context, req AcceptConversationRequestObject) (AcceptConversationResponseObject, error) {
	if err := h.S.Messages.Accept(ctx, req.ConversationId); err != nil {
		return nil, err
	}
	return AcceptConversation204Response{}, nil
}

// RegisterPushDevice stores this install's FCM token (ADR 0031).
func (h *Handlers) RegisterPushDevice(ctx context.Context, req RegisterPushDeviceRequestObject) (RegisterPushDeviceResponseObject, error) {
	if err := h.S.Notifications.RegisterDevice(ctx, req.DeviceId, req.Body.Token, string(req.Body.Platform)); err != nil {
		return nil, err
	}
	return RegisterPushDevice204Response{}, nil
}

// UnregisterPushDevice stops push on this install, for sign-out.
func (h *Handlers) UnregisterPushDevice(ctx context.Context, req UnregisterPushDeviceRequestObject) (UnregisterPushDeviceResponseObject, error) {
	if err := h.S.Notifications.UnregisterDevice(ctx, req.DeviceId); err != nil {
		return nil, err
	}
	return UnregisterPushDevice204Response{}, nil
}
