// Package helpdesk owns customer support tickets (design board "Support
// desk"). Any signed-in user opens tickets and talks to support about
// their own tickets. Agents (role support, recent MFA login) work the
// queue: they assign, prioritise, reply, write internal notes and solve.
// Authorization is checked here, in the service layer.
package helpdesk

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/audit"
	"github.com/benjipro-bayou/loop-media/backend/internal/helpdesk/store"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/db"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// Ticket statuses.
const (
	StatusNew     = "new"
	StatusOpen    = "open"
	StatusPending = "pending"
	StatusSolved  = "solved"
)

// Queue views.
const (
	ViewMine       = "mine"
	ViewUnassigned = "unassigned"
	ViewPending    = "pending"
	ViewSolved     = "solved"
)

// Limits.
const (
	MaxSubjectRunes = 120
	MaxBodyRunes    = 5000
	// MaxMessages caps one conversation; past it the customer opens a new
	// ticket.
	MaxMessages = 200
	// MaxUnsolved caps a customer's unsolved tickets.
	MaxUnsolved = 10
)

// Categories a customer picks from.
var Categories = []string{"account", "payments", "content", "safety", "other"}

// FirstResponseSLA is how soon an agent must answer, by priority (open
// question OQ-D1 until support policy confirms the targets).
var FirstResponseSLA = map[string]time.Duration{
	"urgent": time.Hour,
	"high":   4 * time.Hour,
	"normal": 24 * time.Hour,
	"low":    72 * time.Hour,
}

// Ticket is a support ticket.
type Ticket struct {
	ID              uuid.UUID
	Number          int64
	RequesterID     uuid.UUID
	Subject         string
	Category        string
	Channel         string
	Priority        string
	Status          string
	AssigneeID      *uuid.UUID
	CreatedAt       time.Time
	UpdatedAt       time.Time
	FirstResponseAt *time.Time
	SolvedAt        *time.Time
	SLADueAt        time.Time
	// Messages is filled by Get and Inspect only, oldest first.
	Messages []Message
}

// Message is one entry in a ticket's conversation.
type Message struct {
	ID        uuid.UUID
	AuthorID  uuid.UUID
	FromAgent bool
	Internal  bool
	Body      string
	CreatedAt time.Time
}

// NewTicket is the input to Open.
type NewTicket struct {
	Subject, Category, Body string
	// Channel is "app" or "web".
	Channel string
}

// Change is the input to Update. Nil fields stay as they are.
type Change struct {
	// Assign is "me" (take the ticket) or "nobody" (hand it back).
	Assign   *string
	Priority *string
	Status   *string
}

// Reply is the input to Answer.
type Reply struct {
	Body string
	// Internal notes are only seen by agents and leave the status alone.
	Internal bool
	// Status after a public reply: open, pending (default) or solved.
	Status string
}

// Counts are the queue tab counts.
type Counts struct {
	Mine, Unassigned, Pending int64
	// Breaching is new or open tickets past their first-response SLA.
	Breaching int64
}

// Macro is a canned reply.
type Macro struct {
	ID    uuid.UUID
	Title string
	Body  string
}

// Service is the help desk's public interface.
type Service interface {
	// Open files a ticket for the caller.
	Open(ctx context.Context, in NewTicket) (Ticket, error)
	// Mine lists the caller's tickets, newest first.
	Mine(ctx context.Context, after *httpx.Cursor, limit int) (httpx.Page[Ticket], error)
	// Get returns one of the caller's tickets with its public messages.
	Get(ctx context.Context, id uuid.UUID) (Ticket, error)
	// FollowUp adds the caller's message to their ticket and reopens it.
	FollowUp(ctx context.Context, id uuid.UUID, body string) (Ticket, error)

	// Queue lists tickets in a view, soonest SLA first. Agents only.
	Queue(ctx context.Context, view string, after *httpx.Cursor, limit int) (httpx.Page[Ticket], error)
	// ForRequester lists a customer's tickets, newest first. Agents only.
	ForRequester(ctx context.Context, requester uuid.UUID, after *httpx.Cursor, limit int) (httpx.Page[Ticket], error)
	// Counts returns the queue tab counts. Agents only.
	Counts(ctx context.Context, now time.Time) (Counts, error)
	// Inspect returns a ticket with every message, internal notes too.
	// Agents only.
	Inspect(ctx context.Context, id uuid.UUID) (Ticket, error)
	// Update assigns, prioritises or changes status. Agents only.
	Update(ctx context.Context, id uuid.UUID, c Change) (Ticket, error)
	// Answer adds an agent reply or internal note. Agents only.
	Answer(ctx context.Context, id uuid.UUID, r Reply) (Ticket, error)
	// Macros lists the canned replies. Agents only.
	Macros(ctx context.Context) ([]Macro, error)
}

// New returns the PostgreSQL-backed service.
func New(pool *pgxpool.Pool, stepUp authz.StepUpPolicy) Service {
	return &service{pool: pool, q: store.New(pool), stepUp: stepUp, now: time.Now}
}

type service struct {
	pool   *pgxpool.Pool
	q      *store.Queries
	stepUp authz.StepUpPolicy
	now    func() time.Time
}

func toTicket(t store.HelpdeskTicket) Ticket {
	out := Ticket{ID: t.ID, Number: t.Number, RequesterID: t.RequesterID, Subject: t.Subject, Category: t.Category, Channel: t.Channel,
		Priority: t.Priority, Status: t.Status, CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt, FirstResponseAt: t.FirstResponseAt,
		SolvedAt: t.SolvedAt, SLADueAt: t.SlaDueAt}
	if t.AssigneeID.Valid {
		a := t.AssigneeID.UUID
		out.AssigneeID = &a
	}
	return out
}

func toMessage(m store.HelpdeskMessage) Message {
	return Message{ID: m.ID, AuthorID: m.AuthorID, FromAgent: m.FromAgent, Internal: m.Internal, Body: m.Body, CreatedAt: m.CreatedAt}
}

func checkBody(body string) (string, error) {
	body = strings.TrimSpace(body)
	if body == "" || utf8.RuneCountInString(body) > MaxBodyRunes {
		return "", httpx.Validation("", httpx.FieldError{Field: "body", Message: "must be 1 to 5000 characters"})
	}
	return body, nil
}

func validPriority(p string) bool { _, ok := FirstResponseSLA[p]; return ok }

// defaultPriority: safety reports start high, everything else normal.
func defaultPriority(category string) string {
	if category == "safety" {
		return "high"
	}
	return "normal"
}

func (s *service) Open(ctx context.Context, in NewTicket) (Ticket, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return Ticket{}, err
	}
	in.Subject = strings.TrimSpace(in.Subject)
	var fields []httpx.FieldError
	if in.Subject == "" || utf8.RuneCountInString(in.Subject) > MaxSubjectRunes {
		fields = append(fields, httpx.FieldError{Field: "subject", Message: "must be 1 to 120 characters"})
	}
	if !contains(Categories, in.Category) {
		fields = append(fields, httpx.FieldError{Field: "category", Message: "must be account, payments, content, safety or other"})
	}
	if in.Channel != "app" && in.Channel != "web" {
		fields = append(fields, httpx.FieldError{Field: "channel", Message: "must be app or web"})
	}
	body, err := checkBody(in.Body)
	if err != nil {
		var prob *httpx.Problem
		if errors.As(err, &prob) {
			fields = append(fields, prob.Errors...)
		}
	}
	if len(fields) > 0 {
		return Ticket{}, httpx.Validation("", fields...)
	}
	n, err := s.q.CountUnsolvedByRequester(ctx, p.UserID)
	if err != nil {
		return Ticket{}, err
	}
	if n >= MaxUnsolved {
		return Ticket{}, httpx.Unprocessable("too-many-tickets", "Too many open tickets",
			"you already have 10 tickets waiting; reply on one of them instead")
	}
	priority := defaultPriority(in.Category)
	var out Ticket
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		t, err := q.InsertTicket(ctx, store.InsertTicketParams{ID: uuid.New(), RequesterID: p.UserID, Subject: in.Subject,
			Category: in.Category, Channel: in.Channel, Priority: priority, SlaDueAt: s.now().Add(FirstResponseSLA[priority])})
		if err != nil {
			return err
		}
		m, err := q.InsertMessage(ctx, store.InsertMessageParams{ID: uuid.New(), TicketID: t.ID, AuthorID: p.UserID, Body: body})
		if err != nil {
			return err
		}
		out = toTicket(t)
		out.Messages = []Message{toMessage(m)}
		return nil
	})
	return out, err
}

func page(rows []store.HelpdeskTicket, limit int, key func(Ticket) httpx.Cursor) httpx.Page[Ticket] {
	ts := make([]Ticket, len(rows))
	for i, r := range rows {
		ts[i] = toTicket(r)
	}
	return httpx.BuildPage(ts, limit, key)
}

func byCreated(t Ticket) httpx.Cursor { return httpx.Cursor{At: t.CreatedAt, ID: t.ID} }

func (s *service) byRequester(ctx context.Context, requester uuid.UUID, after *httpx.Cursor, limit int) (httpx.Page[Ticket], error) {
	arg := store.ListTicketsByRequesterParams{RequesterID: requester, RowLimit: httpx.RowLimit(limit)}
	if after != nil {
		arg.AfterAt = &after.At
		arg.AfterID = uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.q.ListTicketsByRequester(ctx, arg)
	if err != nil {
		return httpx.Page[Ticket]{}, err
	}
	return page(rows, limit, byCreated), nil
}

func (s *service) Mine(ctx context.Context, after *httpx.Cursor, limit int) (httpx.Page[Ticket], error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return httpx.Page[Ticket]{}, err
	}
	return s.byRequester(ctx, p.UserID, after, limit)
}

// load returns a ticket with its messages.
func (s *service) load(ctx context.Context, q *store.Queries, t store.HelpdeskTicket, internal bool) (Ticket, error) {
	msgs, err := q.ListMessages(ctx, store.ListMessagesParams{TicketID: t.ID, IncludeInternal: internal, RowLimit: MaxMessages + 1})
	if err != nil {
		return Ticket{}, err
	}
	out := toTicket(t)
	out.Messages = make([]Message, len(msgs))
	for i, m := range msgs {
		out.Messages[i] = toMessage(m)
	}
	return out, nil
}

func (s *service) Get(ctx context.Context, id uuid.UUID) (Ticket, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return Ticket{}, err
	}
	t, err := s.q.GetTicket(ctx, id)
	// Someone else's ticket looks the same as a missing one.
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && t.RequesterID != p.UserID) {
		return Ticket{}, httpx.NotFound("")
	}
	if err != nil {
		return Ticket{}, err
	}
	return s.load(ctx, s.q, t, false)
}

func (s *service) checkRoom(ctx context.Context, q *store.Queries, id uuid.UUID) error {
	n, err := q.CountMessages(ctx, id)
	if err != nil {
		return err
	}
	if n >= MaxMessages {
		return httpx.Unprocessable("ticket-full", "This ticket is full", "this conversation has 200 messages; open a new ticket")
	}
	return nil
}

func (s *service) FollowUp(ctx context.Context, id uuid.UUID, body string) (Ticket, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return Ticket{}, err
	}
	if body, err = checkBody(body); err != nil {
		return Ticket{}, err
	}
	var out Ticket
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		t, err := q.GetTicketForUpdate(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && t.RequesterID != p.UserID) {
			return httpx.NotFound("")
		}
		if err != nil {
			return err
		}
		if err := s.checkRoom(ctx, q, id); err != nil {
			return err
		}
		if _, err := q.InsertMessage(ctx, store.InsertMessageParams{ID: uuid.New(), TicketID: id, AuthorID: p.UserID, Body: body}); err != nil {
			return err
		}
		// A reply to a waiting or solved ticket puts it back in the queue,
		// due again within the priority's response time.
		arg := params(t)
		if t.Status == StatusPending || t.Status == StatusSolved {
			arg.Status, arg.SolvedAt = StatusOpen, nil
			arg.SlaDueAt = s.now().Add(FirstResponseSLA[t.Priority])
		}
		t, err = q.UpdateTicket(ctx, arg)
		if err != nil {
			return err
		}
		out, err = s.load(ctx, q, t, false)
		return err
	})
	return out, err
}

func params(t store.HelpdeskTicket) store.UpdateTicketParams {
	return store.UpdateTicketParams{ID: t.ID, AssigneeID: t.AssigneeID, Priority: t.Priority, Status: t.Status, SlaDueAt: t.SlaDueAt,
		FirstResponseAt: t.FirstResponseAt, SolvedAt: t.SolvedAt}
}

// authorizeAgent checks role and step-up MFA in the service layer.
func (s *service) authorizeAgent(ctx context.Context) (authz.Principal, error) {
	p, err := authz.RequireRole(ctx, authz.RoleSupport)
	if err != nil {
		return p, err
	}
	return p, s.stepUp.Check(p)
}

func (s *service) Queue(ctx context.Context, view string, after *httpx.Cursor, limit int) (httpx.Page[Ticket], error) {
	p, err := s.authorizeAgent(ctx)
	if err != nil {
		return httpx.Page[Ticket]{}, err
	}
	if view != ViewMine && view != ViewUnassigned && view != ViewPending && view != ViewSolved {
		return httpx.Page[Ticket]{}, httpx.Validation("", httpx.FieldError{Field: "view", Message: "must be mine, unassigned, pending or solved"})
	}
	arg := store.ListQueueParams{View: view, AgentID: uuid.NullUUID{UUID: p.UserID, Valid: true}, RowLimit: httpx.RowLimit(limit)}
	if after != nil {
		arg.AfterAt = &after.At
		arg.AfterID = uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.q.ListQueue(ctx, arg)
	if err != nil {
		return httpx.Page[Ticket]{}, err
	}
	return page(rows, limit, func(t Ticket) httpx.Cursor { return httpx.Cursor{At: t.SLADueAt, ID: t.ID} }), nil
}

func (s *service) ForRequester(ctx context.Context, requester uuid.UUID, after *httpx.Cursor, limit int) (httpx.Page[Ticket], error) {
	if _, err := s.authorizeAgent(ctx); err != nil {
		return httpx.Page[Ticket]{}, err
	}
	return s.byRequester(ctx, requester, after, limit)
}

func (s *service) Counts(ctx context.Context, now time.Time) (Counts, error) {
	p, err := s.authorizeAgent(ctx)
	if err != nil {
		return Counts{}, err
	}
	c, err := s.q.QueueCounts(ctx, store.QueueCountsParams{AgentID: uuid.NullUUID{UUID: p.UserID, Valid: true}, Now: now})
	if err != nil {
		return Counts{}, err
	}
	return Counts{Mine: c.Mine, Unassigned: c.Unassigned, Pending: c.Pending, Breaching: c.Breaching}, nil
}

func (s *service) Inspect(ctx context.Context, id uuid.UUID) (Ticket, error) {
	if _, err := s.authorizeAgent(ctx); err != nil {
		return Ticket{}, err
	}
	t, err := s.q.GetTicket(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Ticket{}, httpx.NotFound("")
	}
	if err != nil {
		return Ticket{}, err
	}
	return s.load(ctx, s.q, t, true)
}

// setStatus moves a ticket to status, keeping solved_at in step.
func (s *service) setStatus(arg *store.UpdateTicketParams, status string) {
	arg.Status = status
	if status == StatusSolved {
		if arg.SolvedAt == nil {
			now := s.now()
			arg.SolvedAt = &now
		}
	} else {
		arg.SolvedAt = nil
	}
}

func (s *service) Update(ctx context.Context, id uuid.UUID, c Change) (Ticket, error) {
	p, err := s.authorizeAgent(ctx)
	if err != nil {
		return Ticket{}, err
	}
	var fields []httpx.FieldError
	if c.Assign != nil && *c.Assign != "me" && *c.Assign != "nobody" {
		fields = append(fields, httpx.FieldError{Field: "assign", Message: "must be me or nobody"})
	}
	if c.Priority != nil && !validPriority(*c.Priority) {
		fields = append(fields, httpx.FieldError{Field: "priority", Message: "must be low, normal, high or urgent"})
	}
	if c.Status != nil && *c.Status != StatusOpen && *c.Status != StatusPending && *c.Status != StatusSolved {
		fields = append(fields, httpx.FieldError{Field: "status", Message: "must be open, pending or solved"})
	}
	if len(fields) > 0 {
		return Ticket{}, httpx.Validation("", fields...)
	}
	var out Ticket
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		t, err := q.GetTicketForUpdate(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("")
		}
		if err != nil {
			return err
		}
		arg := params(t)
		details := map[string]any{}
		if c.Assign != nil {
			arg.AssigneeID = uuid.NullUUID{}
			if *c.Assign == "me" {
				arg.AssigneeID = uuid.NullUUID{UUID: p.UserID, Valid: true}
			}
			details["assign"] = *c.Assign
		}
		if c.Priority != nil && *c.Priority != t.Priority {
			arg.Priority = *c.Priority
			// Until the first answer, the due time follows the priority.
			if t.FirstResponseAt == nil {
				arg.SlaDueAt = t.CreatedAt.Add(FirstResponseSLA[arg.Priority])
			}
			details["priority"] = arg.Priority
		}
		if c.Status != nil && *c.Status != t.Status {
			s.setStatus(&arg, *c.Status)
			details["status"] = arg.Status
		}
		if len(details) > 0 {
			if t, err = q.UpdateTicket(ctx, arg); err != nil {
				return err
			}
			if err := audit.Record(ctx, tx, audit.Entry{ActorID: p.UserID, Action: "ticket.updated", SubjectType: "ticket", SubjectID: id,
				Details: details}); err != nil {
				return err
			}
		}
		out, err = s.load(ctx, q, t, true)
		return err
	})
	return out, err
}

func (s *service) Answer(ctx context.Context, id uuid.UUID, r Reply) (Ticket, error) {
	p, err := s.authorizeAgent(ctx)
	if err != nil {
		return Ticket{}, err
	}
	body, err := checkBody(r.Body)
	if err != nil {
		return Ticket{}, err
	}
	if r.Status == "" {
		r.Status = StatusPending
	}
	if r.Status != StatusOpen && r.Status != StatusPending && r.Status != StatusSolved {
		return Ticket{}, httpx.Validation("", httpx.FieldError{Field: "status", Message: "must be open, pending or solved"})
	}
	var out Ticket
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		t, err := q.GetTicketForUpdate(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("")
		}
		if err != nil {
			return err
		}
		if err := s.checkRoom(ctx, q, id); err != nil {
			return err
		}
		if _, err := q.InsertMessage(ctx, store.InsertMessageParams{ID: uuid.New(), TicketID: id, AuthorID: p.UserID, FromAgent: true,
			Internal: r.Internal, Body: body}); err != nil {
			return err
		}
		arg := params(t)
		if !arg.AssigneeID.Valid {
			arg.AssigneeID = uuid.NullUUID{UUID: p.UserID, Valid: true}
		}
		if !r.Internal {
			if arg.FirstResponseAt == nil {
				now := s.now()
				arg.FirstResponseAt = &now
			}
			s.setStatus(&arg, r.Status)
		} else if t.Status == StatusNew {
			arg.Status = StatusOpen // someone is on it
		}
		if t, err = q.UpdateTicket(ctx, arg); err != nil {
			return err
		}
		if !r.Internal {
			if _, err := events.Write(ctx, tx, events.Event{Subject: events.SubjectTicketReplied, Payload: map[string]any{
				"ticket_id": id, "requester_id": t.RequesterID, "status": t.Status,
			}}); err != nil {
				return err
			}
		}
		out, err = s.load(ctx, q, t, true)
		return err
	})
	return out, err
}

func (s *service) Macros(ctx context.Context) ([]Macro, error) {
	if _, err := s.authorizeAgent(ctx); err != nil {
		return nil, err
	}
	rows, err := s.q.ListMacros(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Macro, len(rows))
	for i, m := range rows {
		out[i] = Macro{ID: m.ID, Title: m.Title, Body: m.Body}
	}
	return out, nil
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
