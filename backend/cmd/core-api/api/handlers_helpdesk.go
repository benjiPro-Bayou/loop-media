package api

import (
	"context"
	"time"

	"github.com/benjipro-bayou/loop-media/backend/internal/helpdesk"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// Customer support: tickets for customers (/support) and the agent desk
// (/helpdesk, helpdesk portal).

func supportTicketOut(t helpdesk.Ticket) SupportTicket {
	return SupportTicket{Id: t.ID, Number: t.Number, Subject: t.Subject, Category: TicketCategory(t.Category), Channel: TicketChannel(t.Channel),
		Status: TicketStatus(t.Status), CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt}
}

func supportDetailOut(t helpdesk.Ticket) SupportTicketDetail {
	o := supportTicketOut(t)
	out := SupportTicketDetail{Id: o.Id, Number: o.Number, Subject: o.Subject, Category: o.Category, Channel: o.Channel, Status: o.Status,
		CreatedAt: o.CreatedAt, UpdatedAt: o.UpdatedAt, Messages: make([]SupportMessage, 0, len(t.Messages))}
	for _, m := range t.Messages {
		if m.Internal { // never reaches a customer
			continue
		}
		out.Messages = append(out.Messages, SupportMessage{Id: m.ID, FromAgent: m.FromAgent, Body: m.Body, CreatedAt: m.CreatedAt})
	}
	return out
}

func helpdeskTicketOut(t helpdesk.Ticket) HelpdeskTicket {
	return HelpdeskTicket{Id: t.ID, Number: t.Number, RequesterId: t.RequesterID, Subject: t.Subject, Category: TicketCategory(t.Category),
		Channel: TicketChannel(t.Channel), Priority: TicketPriority(t.Priority), Status: TicketStatus(t.Status), AssigneeId: t.AssigneeID,
		CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt, FirstResponseAt: t.FirstResponseAt, SolvedAt: t.SolvedAt, SlaDueAt: t.SLADueAt}
}

func helpdeskDetailOut(t helpdesk.Ticket) HelpdeskTicketDetail {
	o := helpdeskTicketOut(t)
	out := HelpdeskTicketDetail{Id: o.Id, Number: o.Number, RequesterId: o.RequesterId, Subject: o.Subject, Category: o.Category,
		Channel: o.Channel, Priority: o.Priority, Status: o.Status, AssigneeId: o.AssigneeId, CreatedAt: o.CreatedAt, UpdatedAt: o.UpdatedAt,
		FirstResponseAt: o.FirstResponseAt, SolvedAt: o.SolvedAt, SlaDueAt: o.SlaDueAt, Messages: make([]HelpdeskMessage, len(t.Messages))}
	for i, m := range t.Messages {
		out.Messages[i] = HelpdeskMessage{Id: m.ID, AuthorId: m.AuthorID, FromAgent: m.FromAgent, Internal: m.Internal, Body: m.Body, CreatedAt: m.CreatedAt}
	}
	return out
}

func supportPage(p httpx.Page[helpdesk.Ticket]) SupportTicketPage {
	items := make([]SupportTicket, len(p.Items))
	for i, t := range p.Items {
		items[i] = supportTicketOut(t)
	}
	return SupportTicketPage{Items: items, NextCursor: p.NextCursor}
}

func helpdeskPage(p httpx.Page[helpdesk.Ticket]) HelpdeskTicketPage {
	items := make([]HelpdeskTicket, len(p.Items))
	for i, t := range p.Items {
		items[i] = helpdeskTicketOut(t)
	}
	return HelpdeskTicketPage{Items: items, NextCursor: p.NextCursor}
}

func (h *Handlers) OpenSupportTicket(ctx context.Context, req OpenSupportTicketRequestObject) (OpenSupportTicketResponseObject, error) {
	b := req.Body
	t, err := h.S.Helpdesk.Open(ctx, helpdesk.NewTicket{Subject: b.Subject, Category: string(b.Category), Channel: string(b.Channel), Body: b.Body})
	if err != nil {
		return nil, err
	}
	return OpenSupportTicket201JSONResponse(supportDetailOut(t)), nil
}

func (h *Handlers) ListMySupportTickets(ctx context.Context, req ListMySupportTicketsRequestObject) (ListMySupportTicketsResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	page, err := h.S.Helpdesk.Mine(ctx, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	return ListMySupportTickets200JSONResponse(supportPage(page)), nil
}

func (h *Handlers) GetSupportTicket(ctx context.Context, req GetSupportTicketRequestObject) (GetSupportTicketResponseObject, error) {
	t, err := h.S.Helpdesk.Get(ctx, req.TicketId)
	if err != nil {
		return nil, err
	}
	return GetSupportTicket200JSONResponse(supportDetailOut(t)), nil
}

func (h *Handlers) AddSupportMessage(ctx context.Context, req AddSupportMessageRequestObject) (AddSupportMessageResponseObject, error) {
	t, err := h.S.Helpdesk.FollowUp(ctx, req.TicketId, req.Body.Body)
	if err != nil {
		return nil, err
	}
	return AddSupportMessage200JSONResponse(supportDetailOut(t)), nil
}

func (h *Handlers) ListHelpdeskQueue(ctx context.Context, req ListHelpdeskQueueRequestObject) (ListHelpdeskQueueResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	view := helpdesk.ViewMine
	if req.Params.View != nil {
		view = string(*req.Params.View)
	}
	page, err := h.S.Helpdesk.Queue(ctx, view, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	return ListHelpdeskQueue200JSONResponse(helpdeskPage(page)), nil
}

func (h *Handlers) ListRequesterTickets(ctx context.Context, req ListRequesterTicketsRequestObject) (ListRequesterTicketsResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	page, err := h.S.Helpdesk.ForRequester(ctx, req.UserId, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	return ListRequesterTickets200JSONResponse(helpdeskPage(page)), nil
}

func (h *Handlers) GetHelpdeskStats(ctx context.Context, _ GetHelpdeskStatsRequestObject) (GetHelpdeskStatsResponseObject, error) {
	c, err := h.S.Helpdesk.Counts(ctx, time.Now())
	if err != nil {
		return nil, err
	}
	return GetHelpdeskStats200JSONResponse{Mine: c.Mine, Unassigned: c.Unassigned, Pending: c.Pending, BreachingSla: c.Breaching}, nil
}

func (h *Handlers) ListHelpdeskMacros(ctx context.Context, _ ListHelpdeskMacrosRequestObject) (ListHelpdeskMacrosResponseObject, error) {
	ms, err := h.S.Helpdesk.Macros(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]HelpdeskMacro, len(ms))
	for i, m := range ms {
		items[i] = HelpdeskMacro{Id: m.ID, Title: m.Title, Body: m.Body}
	}
	return ListHelpdeskMacros200JSONResponse{Items: items}, nil
}

func (h *Handlers) GetHelpdeskTicket(ctx context.Context, req GetHelpdeskTicketRequestObject) (GetHelpdeskTicketResponseObject, error) {
	t, err := h.S.Helpdesk.Inspect(ctx, req.TicketId)
	if err != nil {
		return nil, err
	}
	return GetHelpdeskTicket200JSONResponse(helpdeskDetailOut(t)), nil
}

func (h *Handlers) UpdateHelpdeskTicket(ctx context.Context, req UpdateHelpdeskTicketRequestObject) (UpdateHelpdeskTicketResponseObject, error) {
	b := req.Body
	var c helpdesk.Change
	if b.Assign != nil {
		s := string(*b.Assign)
		c.Assign = &s
	}
	if b.Priority != nil {
		s := string(*b.Priority)
		c.Priority = &s
	}
	if b.Status != nil {
		s := string(*b.Status)
		c.Status = &s
	}
	t, err := h.S.Helpdesk.Update(ctx, req.TicketId, c)
	if err != nil {
		return nil, err
	}
	return UpdateHelpdeskTicket200JSONResponse(helpdeskDetailOut(t)), nil
}

func (h *Handlers) ReplyHelpdeskTicket(ctx context.Context, req ReplyHelpdeskTicketRequestObject) (ReplyHelpdeskTicketResponseObject, error) {
	b := req.Body
	r := helpdesk.Reply{Body: b.Body, Internal: deref(b.Internal)}
	if b.Status != nil {
		r.Status = string(*b.Status)
	}
	t, err := h.S.Helpdesk.Answer(ctx, req.TicketId, r)
	if err != nil {
		return nil, err
	}
	return ReplyHelpdeskTicket200JSONResponse(helpdeskDetailOut(t)), nil
}
