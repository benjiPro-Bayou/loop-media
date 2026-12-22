// Package notifications keeps each user's in-app notifications (activity):
// new followers, likes and comments on their videos, and the outcome of
// their reports. It fills them from JetStream events (Handle) and serves
// them to their owner.
package notifications

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/notifications/store"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
	"github.com/benjipro-bayou/loop-media/backend/internal/realtime"
)

// Kinds of notification.
const (
	KindFollow         = "follow"
	KindLike           = "like"
	KindComment        = "comment"
	KindReportDecided  = "report_decided"
	KindUploadRejected = "upload_rejected"
	KindSupportReply   = "support_reply"
	KindAccountAction  = "account_action"
	KindVideoRemoved   = "video_removed"
	KindAppealDecided  = "appeal_decided"
	// KindCommentReply is a reply to the user's comment (ADR 0059),
	// KindCommentGift a gift for it from the video's creator (ADR 0060).
	KindCommentReply = "comment_reply"
	KindCommentGift  = "comment_gift"
	// KindFollowRequest asks a private account to let someone follow,
	// KindFollowAccepted tells them it did (ADR 0063).
	KindFollowRequest  = "follow_request"
	KindFollowAccepted = "follow_accepted"
	// KindNewPost: someone the user asked to hear from posted (ADR 0067).
	KindNewPost = "new_post"
	// KindMention: see mentions.go.
)

// Subjects are the events the consumer subscribes to.
var Subjects = []string{events.SubjectUserFollowed, events.SubjectVideoLiked, events.SubjectCommentCreated, events.SubjectReportDecided, events.SubjectVideoRejected,
	events.SubjectTicketReplied, events.SubjectAccountActioned, events.SubjectContentRemoved, events.SubjectAppealDecided,
	events.SubjectVideoPublished, events.SubjectCommentGifted, events.SubjectFollowRequested}

// Notification is one item in a user's activity.
type Notification struct {
	ID        uuid.UUID
	Kind      string
	ActorID   *uuid.UUID
	VideoID   *uuid.UUID
	CommentID *uuid.UUID
	ReportID  *uuid.UUID
	TicketID  *uuid.UUID
	AppealID  *uuid.UUID
	// Status is the report outcome for report_decided, the reason for
	// upload_rejected and video_removed, the ticket status for
	// support_reply, the action for account_action, the outcome for
	// appeal_decided and the gift's name for comment_gift.
	Status    string
	CreatedAt time.Time
	Read      bool
}

// Service is the notifications module's public interface.
type Service interface {
	// Handle turns one event into at most one notification. Idempotent.
	Handle(ctx context.Context, id uuid.UUID, subject string, payload []byte) error
	// List returns the caller's notifications, newest first.
	List(ctx context.Context, after *httpx.Cursor, limit int) (httpx.Page[Notification], error)
	// Unread counts the caller's unread notifications.
	Unread(ctx context.Context) (int64, error)
	// MarkAllRead marks every notification of the caller read.
	MarkAllRead(ctx context.Context) error
	// RegisterDevice stores this install's push token for the caller.
	RegisterDevice(ctx context.Context, deviceID uuid.UUID, token, platform string) error
	// UnregisterDevice removes the caller's install; others are untouched.
	UnregisterDevice(ctx context.Context, deviceID uuid.UUID) error
}

// New returns the PostgreSQL-backed service.
func New(pool *pgxpool.Pool, opts ...Option) Service {
	s := &service{pool: pool, q: store.New(pool), live: realtime.Nop{}}
	for _, o := range opts {
		o(s)
	}
	return s
}

// Option configures the service.
type Option func(*service)

// WithNotifier tells the owner's open apps about each new notification
// (ADR 0032).
func WithNotifier(n realtime.Notifier) Option {
	return func(s *service) {
		if n != nil {
			s.live = n
		}
	}
}

type service struct {
	pool *pgxpool.Pool
	q    *store.Queries
	live realtime.Notifier
	aud  Audience
}

type payload struct {
	FollowerID uuid.UUID `json:"follower_id"`
	FolloweeID uuid.UUID `json:"followee_id"`
	UserID     uuid.UUID `json:"user_id"`
	VideoID    uuid.UUID `json:"video_id"`
	CreatorID  uuid.UUID `json:"creator_id"`
	CommentID  uuid.UUID `json:"comment_id"`
	AuthorID   uuid.UUID `json:"author_id"`
	// ParentAuthorID wrote the comment a reply answers (comment.created).
	ParentAuthorID uuid.UUID `json:"parent_author_id"`
	// Gift is the gift's name (comment.gifted).
	Approved   bool      `json:"approved"` // user.followed after a request
	Gift       string    `json:"gift"`
	ReportID   uuid.UUID `json:"report_id"`
	ReporterID uuid.UUID `json:"reporter_id"`
	Status     string    `json:"status"`
	Reason     string    `json:"reason"`
	TicketID   uuid.UUID `json:"ticket_id"`
	Requester  uuid.UUID `json:"requester_id"`
	Action     string    `json:"action"`
	AppealID   uuid.UUID `json:"appeal_id"`
	// Body (comment.created) and Caption (video.published) carry @mentions.
	Body        string     `json:"body"`
	Caption     string     `json:"caption"`
	PublishedAt *time.Time `json:"published_at"`
	// Audience and Update (video.published, ADR 0045): a video only its
	// creator sees, or a changed audience, mentions nobody.
	Audience string `json:"audience"`
	Update   bool   `json:"update"`
}

func ref(id uuid.UUID) uuid.NullUUID { return uuid.NullUUID{UUID: id, Valid: id != uuid.Nil} }

func (s *service) Handle(ctx context.Context, id uuid.UUID, subject string, body []byte) error {
	var p payload
	if err := json.Unmarshal(body, &p); err != nil {
		return nil // malformed events are skipped, not retried forever
	}
	now := time.Now().UTC()
	mentions, err := s.aud.mentioned(ctx, id, subject, p, now)
	if err != nil {
		return err
	}
	for _, m := range mentions {
		err := s.insert(ctx, store.InsertNotificationParams{ID: m.ID, UserID: m.UserID, Kind: KindMention, ActorID: ref(m.ActorID),
			VideoID: ref(m.VideoID), CommentID: ref(m.Comment), CreatedAt: now})
		if err != nil {
			return err
		}
	}
	posts, err := s.aud.postFollowers(ctx, subject, p, mentions, now)
	if err != nil {
		return err
	}
	for _, m := range posts {
		err := s.insert(ctx, store.InsertNotificationParams{ID: m.ID, UserID: m.UserID, Kind: KindNewPost, ActorID: ref(m.ActorID), VideoID: ref(m.VideoID), CreatedAt: now})
		if err != nil {
			return err
		}
	}
	if to := p.replied(subject); to != uuid.Nil {
		err := s.insert(ctx, store.InsertNotificationParams{ID: replyID(id), UserID: to, Kind: KindCommentReply, ActorID: ref(p.AuthorID),
			VideoID: ref(p.VideoID), CommentID: ref(p.CommentID), CreatedAt: now})
		if err != nil {
			return err
		}
	}
	n := store.InsertNotificationParams{ID: id, CreatedAt: now}
	switch subject {
	case events.SubjectUserFollowed:
		n.UserID, n.Kind, n.ActorID = p.FolloweeID, KindFollow, ref(p.FollowerID)
		if p.Approved {
			n.UserID, n.Kind, n.ActorID = p.FollowerID, KindFollowAccepted, ref(p.FolloweeID)
		}
	case events.SubjectFollowRequested:
		n.UserID, n.Kind, n.ActorID = p.FolloweeID, KindFollowRequest, ref(p.FollowerID)
	case events.SubjectVideoLiked:
		n.UserID, n.Kind, n.ActorID, n.VideoID = p.CreatorID, KindLike, ref(p.UserID), ref(p.VideoID)
	case events.SubjectCommentCreated:
		n.UserID, n.Kind, n.ActorID, n.VideoID, n.CommentID = p.CreatorID, KindComment, ref(p.AuthorID), ref(p.VideoID), ref(p.CommentID)
	case events.SubjectCommentGifted:
		n.UserID, n.Kind, n.ActorID, n.VideoID, n.CommentID, n.Status = p.AuthorID, KindCommentGift, ref(p.CreatorID), ref(p.VideoID), ref(p.CommentID), clip(p.Gift)
	case events.SubjectReportDecided:
		n.UserID, n.Kind, n.ReportID, n.Status = p.ReporterID, KindReportDecided, ref(p.ReportID), p.Status
	case events.SubjectVideoRejected:
		n.UserID, n.Kind, n.VideoID, n.Status = p.CreatorID, KindUploadRejected, ref(p.VideoID), p.Reason
	case events.SubjectTicketReplied:
		n.UserID, n.Kind, n.TicketID, n.Status = p.Requester, KindSupportReply, ref(p.TicketID), p.Status
	case events.SubjectAccountActioned:
		n.UserID, n.Kind, n.Status = p.UserID, KindAccountAction, p.Action
	case events.SubjectContentRemoved:
		n.UserID, n.Kind, n.VideoID, n.Status = p.CreatorID, KindVideoRemoved, ref(p.VideoID), clip(p.Reason)
	case events.SubjectAppealDecided:
		n.UserID, n.Kind, n.AppealID, n.VideoID, n.Status = p.UserID, KindAppealDecided, ref(p.AppealID), ref(p.VideoID), p.Status
	default:
		return nil
	}
	// Nobody is told about their own actions.
	if n.UserID == uuid.Nil || (n.ActorID.Valid && n.ActorID.UUID == n.UserID) {
		return nil
	}
	return s.insert(ctx, n)
}

// replied returns who a comment.created event answers: the author of the
// comment replied to, unless they wrote the reply themselves or own the
// video (they already get the comment).
func (p payload) replied(subject string) uuid.UUID {
	if subject != events.SubjectCommentCreated || p.ParentAuthorID == p.AuthorID || p.ParentAuthorID == p.CreatorID {
		return uuid.Nil
	}
	return p.ParentAuthorID
}

// replyID derives the reply notification's ID from its event, so
// redelivery is harmless.
func replyID(event uuid.UUID) uuid.UUID { return uuid.NewSHA1(event, []byte("reply")) }

func (s *service) insert(ctx context.Context, n store.InsertNotificationParams) error {
	if err := s.q.InsertNotification(ctx, n); err != nil {
		return err
	}
	s.live.Notify(ctx, n.UserID, realtime.Frame{Type: realtime.TypeNotification, Data: map[string]string{"id": n.ID.String(), "kind": n.Kind}})
	return nil
}

func ptr(n uuid.NullUUID) *uuid.UUID {
	if !n.Valid {
		return nil
	}
	return &n.UUID
}

func (s *service) List(ctx context.Context, after *httpx.Cursor, limit int) (httpx.Page[Notification], error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return httpx.Page[Notification]{}, err
	}
	arg := store.ListNotificationsParams{UserID: p.UserID, RowLimit: httpx.RowLimit(limit)}
	if after != nil {
		arg.AfterAt = &after.At
		arg.AfterID = uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.q.ListNotifications(ctx, arg)
	if err != nil {
		return httpx.Page[Notification]{}, err
	}
	out := make([]Notification, len(rows))
	for i, r := range rows {
		out[i] = Notification{ID: r.ID, Kind: r.Kind, ActorID: ptr(r.ActorID), VideoID: ptr(r.VideoID), CommentID: ptr(r.CommentID),
			ReportID: ptr(r.ReportID), TicketID: ptr(r.TicketID), AppealID: ptr(r.AppealID), Status: r.Status, CreatedAt: r.CreatedAt, Read: r.ReadAt != nil}
	}
	return httpx.BuildPage(out, limit, func(n Notification) httpx.Cursor { return httpx.Cursor{At: n.CreatedAt, ID: n.ID} }), nil
}

func (s *service) Unread(ctx context.Context) (int64, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return 0, err
	}
	return s.q.CountUnread(ctx, p.UserID)
}

func (s *service) MarkAllRead(ctx context.Context) error {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return err
	}
	_, err = s.q.MarkAllRead(ctx, p.UserID)
	return err
}

// clip keeps a reason within the 40-character status column.
func clip(s string) string {
	r := []rune(s)
	if len(r) > 40 {
		return string(r[:39]) + "…"
	}
	return s
}

// Retention is how long notifications are kept (ADR 0013, OQ-N2 default).
const Retention = 90 * 24 * time.Hour

// Purge deletes notifications older than Retention and returns how many.
// It is for the hourly retention job, never for a request handler.
func Purge(ctx context.Context, pool *pgxpool.Pool, now time.Time) (int64, error) {
	before := now.Add(-Retention)
	q := store.New(pool)
	n, err := q.PurgeNotificationsBefore(ctx, before)
	if err != nil {
		return n, err
	}
	d, err := q.PurgeDeliveriesBefore(ctx, before)
	return n + d, err
}
