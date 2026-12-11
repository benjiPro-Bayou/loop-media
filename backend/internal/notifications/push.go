package notifications

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/notifications/store"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/push"
)

// PushSubjects are the events that also reach the user's devices: the same
// activity the app shows (ADR 0031).
var PushSubjects = Subjects

// Pusher sends activity as push notifications to the user's devices.
type Pusher struct {
	q    *store.Queries
	send push.Sender
}

// NewPusher returns the consumer handler.
func NewPusher(pool *pgxpool.Pool, sender push.Sender) *Pusher {
	return &Pusher{q: store.New(pool), send: sender}
}

const channelPush = "push"

// Handle sends one notification per device for each event, at most once per
// event. Tokens FCM reports as unregistered are forgotten. If any device
// fails for another reason the event is retried (devices already sent to
// may get it twice; FCM collapses nothing for us here).
func (p *Pusher) Handle(ctx context.Context, id uuid.UUID, subject string, body []byte) error {
	var pl payload
	if err := json.Unmarshal(body, &pl); err != nil {
		return nil
	}
	user, title, text, data := pushNotice(subject, pl)
	if user == uuid.Nil {
		return nil
	}
	tokens, err := p.q.ListPushTokens(ctx, user)
	if err != nil || len(tokens) == 0 {
		return err
	}
	n, err := p.q.ClaimDelivery(ctx, store.ClaimDeliveryParams{EventID: id, Channel: channelPush})
	if err != nil || n == 0 {
		return err
	}
	var failed error
	for _, t := range tokens {
		err := p.send.Send(ctx, push.Message{Token: t, Title: title, Body: text, Data: data})
		switch {
		case errors.Is(err, push.ErrUnregistered):
			if err := p.q.DeletePushToken(ctx, t); err != nil {
				failed = errors.Join(failed, err)
			}
		case err != nil:
			failed = errors.Join(failed, err)
		}
	}
	if failed != nil {
		if rerr := p.q.ReleaseDelivery(context.WithoutCancel(ctx), store.ReleaseDeliveryParams{EventID: id, Channel: channelPush}); rerr != nil {
			failed = errors.Join(failed, rerr)
		}
		return fmt.Errorf("push notice: %w", failed)
	}
	return nil
}

// pushNotice renders the push for one event; a nil user means none. Texts
// name no other user: a lock screen is not private.
func pushNotice(subject string, p payload) (uuid.UUID, string, string, map[string]string) {
	data := func(kind string, kv ...string) map[string]string {
		m := map[string]string{"kind": kind}
		for i := 0; i+1 < len(kv); i += 2 {
			if kv[i+1] != "" && kv[i+1] != uuid.Nil.String() {
				m[kv[i]] = kv[i+1]
			}
		}
		return m
	}
	switch subject {
	case events.SubjectUserFollowed:
		if p.FollowerID == p.FolloweeID {
			return uuid.Nil, "", "", nil
		}
		return p.FolloweeID, "New follower", "Someone started following you.", data(KindFollow, "actor_id", p.FollowerID.String())
	case events.SubjectVideoLiked:
		if p.UserID == p.CreatorID {
			return uuid.Nil, "", "", nil
		}
		return p.CreatorID, "New like", "Someone liked your video.", data(KindLike, "video_id", p.VideoID.String())
	case events.SubjectCommentCreated:
		if p.AuthorID == p.CreatorID {
			return uuid.Nil, "", "", nil
		}
		return p.CreatorID, "New comment", "Someone commented on your video.", data(KindComment, "video_id", p.VideoID.String(), "comment_id", p.CommentID.String())
	case events.SubjectReportDecided:
		return p.ReporterID, "Report reviewed", "We reviewed something you reported.", data(KindReportDecided, "report_id", p.ReportID.String())
	case events.SubjectVideoRejected:
		return p.CreatorID, "Upload not published", "One of your uploads could not be published.", data(KindUploadRejected, "video_id", p.VideoID.String())
	case events.SubjectTicketReplied:
		return p.Requester, "Support replied", "There is a new reply to your support request.", data(KindSupportReply, "ticket_id", p.TicketID.String())
	case events.SubjectAccountActioned:
		return p.UserID, "Account update", "There is an update about your account.", data(KindAccountAction)
	case events.SubjectContentRemoved:
		return p.CreatorID, "Video removed", "One of your videos was removed.", data(KindVideoRemoved, "video_id", p.VideoID.String())
	case events.SubjectAppealDecided:
		return p.UserID, "Appeal decided", "Your appeal was reviewed.", data(KindAppealDecided, "appeal_id", p.AppealID.String())
	}
	return uuid.Nil, "", "", nil
}
