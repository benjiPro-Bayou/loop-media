// Package messages holds one-to-one direct messages. Only the two members
// of a conversation can see it; users who blocked each other cannot start
// one or send in one. A conversation someone else started stays in the
// recipient's Requests until they accept it, reply, or follow the sender
// (message requests, OQ-N3 default).
package messages

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/messages/store"
	"github.com/benjipro-bayou/loop-media/backend/internal/moderation/rules"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/db"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
	"github.com/benjipro-bayou/loop-media/backend/internal/realtime"
	"github.com/benjipro-bayou/loop-media/backend/internal/social"
	"github.com/benjipro-bayou/loop-media/backend/internal/users"
)

// MaxBodyRunes is the longest message.
const MaxBodyRunes = 1000

// Message is one message.
type Message struct {
	ID             uuid.UUID
	ConversationID uuid.UUID
	SenderID       uuid.UUID
	Body           string
	// VideoID is a video shared with the message (ADR 0067).
	VideoID   *uuid.UUID
	CreatedAt time.Time
}

// Conversation is a conversation as one member sees it.
type Conversation struct {
	ID          uuid.UUID
	OtherUserID uuid.UUID
	LastMessage *Message
	Unread      bool
	// Request is true while the caller has not accepted the conversation.
	Request   bool
	UpdatedAt time.Time
}

// Service is the messages module's public interface.
type Service interface {
	// Open returns the caller's conversation with a user, creating it.
	Open(ctx context.Context, userID uuid.UUID) (Conversation, error)
	// List returns the caller's conversations that have messages, most
	// recent first: accepted ones, or with requests the unaccepted ones.
	List(ctx context.Context, requests bool, after *httpx.Cursor, limit int) (httpx.Page[Conversation], error)
	// Accept moves a conversation from the caller's Requests to the inbox.
	Accept(ctx context.Context, conversationID uuid.UUID) error
	// Messages returns a conversation's messages, newest first.
	Messages(ctx context.Context, conversationID uuid.UUID, after *httpx.Cursor, limit int) (httpx.Page[Message], error)
	// Send adds a message.
	Send(ctx context.Context, conversationID uuid.UUID, body string, video *uuid.UUID) (Message, error)
	// MarkRead records that the caller has read the conversation.
	MarkRead(ctx context.Context, conversationID uuid.UUID) error
}

// New returns the PostgreSQL-backed service.
// filter screens message text (ADR 0024); nil means no screening.
func New(pool *pgxpool.Pool, people users.Service, soc social.Service, filter rules.Filter, opts ...Option) Service {
	if filter == nil {
		filter = rules.None{}
	}
	s := &service{pool: pool, q: store.New(pool), users: people, social: soc, filter: filter, live: realtime.Nop{}}
	for _, o := range opts {
		o(s)
	}
	return s
}

// Option configures the service.
type Option func(*service)

// WithSettings enforces "who can message me" and a parent's DMs-off
// control (ADR 0042).
func WithSettings(f users.SettingsFunc) Option { return func(s *service) { s.settings = f } }

var errDMRestricted = httpx.Unprocessable("messages-restricted", "Messages are limited",
	"this account only takes messages from some people, or direct messages are off")

// mayMessage applies the sender's and the recipient's message settings.
func (s *service) mayMessage(ctx context.Context, from, to uuid.UUID) error {
	if s.settings == nil {
		return nil
	}
	mine, err := s.settings(ctx, from)
	if err != nil {
		return err
	}
	if mine.Privacy.DirectMessages == users.NoOne {
		return errDMRestricted
	}
	theirs, err := s.settings(ctx, to)
	if err != nil {
		return err
	}
	ok, err := users.Reaches(ctx, theirs.Privacy.DirectMessages, to, from, s.social.Follows)
	if err != nil {
		return err
	}
	if !ok {
		return errDMRestricted
	}
	return nil
}

// WithNotifier tells both members' open apps about each new message
// (ADR 0032).
func WithNotifier(n realtime.Notifier) Option {
	return func(s *service) {
		if n != nil {
			s.live = n
		}
	}
}

type service struct {
	pool     *pgxpool.Pool
	q        *store.Queries
	users    users.Service
	social   social.Service
	filter   rules.Filter
	live     realtime.Notifier
	settings users.SettingsFunc
}

func pair(a, b uuid.UUID) (uuid.UUID, uuid.UUID) {
	if strings.Compare(a.String(), b.String()) < 0 {
		return a, b
	}
	return b, a
}

func other(c store.MessagesConversation, me uuid.UUID) uuid.UUID {
	if c.UserA == me {
		return c.UserB
	}
	return c.UserA
}

var (
	errBlocked = httpx.Forbidden("one of you has blocked the other")
	errClosed  = httpx.Unprocessable("account-unavailable", "Account not available", "this person is not on Loop any more")
)

func (s *service) Open(ctx context.Context, userID uuid.UUID) (Conversation, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return Conversation{}, err
	}
	if userID == p.UserID {
		return Conversation{}, httpx.Unprocessable("self-action", "Not allowed on yourself", "you cannot message yourself")
	}
	if _, err := s.users.Get(ctx, userID); err != nil {
		return Conversation{}, err
	}
	if blocked, err := s.social.Blocked(ctx, p.UserID, userID); err != nil {
		return Conversation{}, err
	} else if blocked {
		return Conversation{}, errBlocked
	}
	if err := s.mayMessage(ctx, p.UserID, userID); err != nil {
		return Conversation{}, err
	}
	a, b := pair(p.UserID, userID)
	var c store.MessagesConversation
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		var err error
		if c, err = q.UpsertConversation(ctx, store.UpsertConversationParams{ID: uuid.New(), UserA: a, UserB: b}); err != nil {
			return err
		}
		// Opening a conversation yourself accepts it.
		return q.Accept(ctx, store.AcceptParams{ConversationID: c.ID, UserID: p.UserID})
	})
	if err != nil {
		return Conversation{}, err
	}
	return Conversation{ID: c.ID, OtherUserID: userID, UpdatedAt: c.LastMessageAt}, nil
}

// member loads a conversation the caller belongs to; anything else is 404.
func (s *service) member(ctx context.Context, id uuid.UUID) (authz.Principal, store.MessagesConversation, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return p, store.MessagesConversation{}, err
	}
	c, err := s.q.GetConversation(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && c.UserA != p.UserID && c.UserB != p.UserID) {
		return p, c, httpx.NotFound("conversation not found")
	}
	return p, c, err
}

func (s *service) List(ctx context.Context, requests bool, after *httpx.Cursor, limit int) (httpx.Page[Conversation], error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return httpx.Page[Conversation]{}, err
	}
	arg := store.ListConversationsParams{UserID: p.UserID, Requests: requests, RowLimit: httpx.RowLimit(limit)}
	if after != nil {
		arg.AfterAt = &after.At
		arg.AfterID = uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.q.ListConversations(ctx, arg)
	if err != nil {
		return httpx.Page[Conversation]{}, err
	}
	out := make([]Conversation, len(rows))
	for i, r := range rows {
		c := store.MessagesConversation{UserA: r.UserA, UserB: r.UserB}
		last := &Message{ID: r.LastID, ConversationID: r.ID, SenderID: r.LastSenderID, Body: r.LastBody, VideoID: videoRef(r.LastVideoID), CreatedAt: r.LastCreatedAt}
		unread := r.LastSenderID != p.UserID && (r.LastReadAt == nil || r.LastCreatedAt.After(*r.LastReadAt))
		out[i] = Conversation{ID: r.ID, OtherUserID: other(c, p.UserID), LastMessage: last, Unread: unread, Request: requests, UpdatedAt: r.LastMessageAt}
	}
	return httpx.BuildPage(out, limit, func(c Conversation) httpx.Cursor { return httpx.Cursor{At: c.UpdatedAt, ID: c.ID} }), nil
}

func (s *service) Messages(ctx context.Context, id uuid.UUID, after *httpx.Cursor, limit int) (httpx.Page[Message], error) {
	if _, _, err := s.member(ctx, id); err != nil {
		return httpx.Page[Message]{}, err
	}
	arg := store.ListMessagesParams{ConversationID: id, RowLimit: httpx.RowLimit(limit)}
	if after != nil {
		arg.AfterAt = &after.At
		arg.AfterID = uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.q.ListMessages(ctx, arg)
	if err != nil {
		return httpx.Page[Message]{}, err
	}
	out := make([]Message, len(rows))
	for i, m := range rows {
		out[i] = toMessage(m)
	}
	return httpx.BuildPage(out, limit, func(m Message) httpx.Cursor { return httpx.Cursor{At: m.CreatedAt, ID: m.ID} }), nil
}

func toMessage(m store.MessagesMessage) Message {
	return Message{ID: m.ID, ConversationID: m.ConversationID, SenderID: m.SenderID, Body: m.Body, VideoID: videoRef(m.VideoID), CreatedAt: m.CreatedAt}
}

func videoRef(id uuid.NullUUID) *uuid.UUID {
	if !id.Valid {
		return nil
	}
	return &id.UUID
}

func (s *service) Send(ctx context.Context, id uuid.UUID, body string, video *uuid.UUID) (Message, error) {
	if err := authz.RequireNotRestricted(ctx); err != nil {
		return Message{}, err
	}
	body = strings.TrimSpace(body)
	if n := utf8.RuneCountInString(body); n < 1 || n > MaxBodyRunes {
		return Message{}, httpx.Validation("", httpx.FieldError{Field: "body", Message: "must be 1 to 1000 characters"})
	}
	p, c, err := s.member(ctx, id)
	if err != nil {
		return Message{}, err
	}
	to := other(c, p.UserID)
	if blocked, err := s.social.Blocked(ctx, p.UserID, to); err != nil {
		return Message{}, err
	} else if blocked {
		return Message{}, errBlocked
	}
	if closed, err := s.users.ClosedAmong(ctx, []uuid.UUID{to}); err != nil {
		return Message{}, err
	} else if len(closed) > 0 {
		return Message{}, errClosed
	}
	if err := s.mayMessage(ctx, p.UserID, to); err != nil {
		return Message{}, err
	}
	var shared uuid.NullUUID
	if video != nil {
		shared = uuid.NullUUID{UUID: *video, Valid: true}
	}
	verdict, err := s.filter.Screen(ctx, rules.SurfaceMessage, p.UserID, body)
	if err != nil {
		return Message{}, err
	}
	follows, err := s.social.Follows(ctx, to, p.UserID)
	if err != nil {
		return Message{}, err
	}
	var out Message
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		m, err := q.InsertMessage(ctx, store.InsertMessageParams{ID: uuid.New(), ConversationID: id, SenderID: p.UserID, Body: body, VideoID: shared})
		if err != nil {
			return err
		}
		if err := q.TouchConversation(ctx, store.TouchConversationParams{ID: id, At: m.CreatedAt}); err != nil {
			return err
		}
		// The sender has read their own conversation up to this message,
		// and writing in it accepts it.
		if err := q.MarkRead(ctx, store.MarkReadParams{ConversationID: id, UserID: p.UserID}); err != nil {
			return err
		}
		if err := q.Accept(ctx, store.AcceptParams{ConversationID: id, UserID: p.UserID}); err != nil {
			return err
		}
		// Someone who follows the sender gets the message in the inbox.
		if follows {
			if err := q.Accept(ctx, store.AcceptParams{ConversationID: id, UserID: to}); err != nil {
				return err
			}
		}
		out = toMessage(m)
		// A message is private, so a review report points at the sender's
		// account; the reviewer sees the rule, not the conversation.
		if err := s.filter.Review(ctx, tx, verdict, p.UserID, rules.Target{Type: "user", ID: p.UserID}); err != nil {
			return err
		}
		// No message text in the event: consumers fetch it if they need it.
		_, err = events.Write(ctx, tx, events.Event{Subject: events.SubjectMessageSent, Payload: map[string]any{
			"message_id": m.ID, "conversation_id": id, "sender_id": p.UserID, "recipient_id": to,
		}})
		return err
	})
	if err == nil {
		// After commit, so an app that re-reads at once finds the message.
		f := realtime.Frame{Type: realtime.TypeMessage, Data: map[string]string{"conversation_id": id.String(), "message_id": out.ID.String()}}
		s.live.Notify(ctx, to, f)
		s.live.Notify(ctx, p.UserID, f) // the sender's other devices
	}
	return out, err
}

func (s *service) MarkRead(ctx context.Context, id uuid.UUID) error {
	p, _, err := s.member(ctx, id)
	if err != nil {
		return err
	}
	return s.q.MarkRead(ctx, store.MarkReadParams{ConversationID: id, UserID: p.UserID})
}

func (s *service) Accept(ctx context.Context, id uuid.UUID) error {
	p, c, err := s.member(ctx, id)
	if err != nil {
		return err
	}
	if blocked, err := s.social.Blocked(ctx, p.UserID, other(c, p.UserID)); err != nil {
		return err
	} else if blocked {
		return errBlocked
	}
	return s.q.Accept(ctx, store.AcceptParams{ConversationID: id, UserID: p.UserID})
}
