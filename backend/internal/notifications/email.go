package notifications

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/notifications/store"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/mail"
)

// EmailSubjects are the events that also reach the user by email: actions
// on their account, removed videos and appeal outcomes (ADR 0030, decision
// 8 in the open-decisions doc). Everything else stays in-app.
var EmailSubjects = []string{events.SubjectAccountActioned, events.SubjectContentRemoved, events.SubjectAppealDecided}

// ErrNoAddress means the user has no email address on file; the notice is
// skipped, not retried.
var ErrNoAddress = errors.New("no email address")

// Addresses finds a user's email address (Keycloak, through the directory
// service account).
type Addresses interface {
	Email(ctx context.Context, userID uuid.UUID) (string, error)
}

// Emailer sends enforcement and appeal notices by email.
type Emailer struct {
	q    *store.Queries
	to   Addresses
	mail mail.Sender
}

// NewEmailer returns the consumer handler.
func NewEmailer(pool *pgxpool.Pool, to Addresses, sender mail.Sender) *Emailer {
	return &Emailer{q: store.New(pool), to: to, mail: sender}
}

const channelEmail = "email"

// Handle sends at most one email per event, also when JetStream delivers the
// event again. A failed send is retried by redelivery.
func (e *Emailer) Handle(ctx context.Context, id uuid.UUID, subject string, body []byte) error {
	var p payload
	if err := json.Unmarshal(body, &p); err != nil {
		return nil
	}
	user, subj, text := notice(subject, p)
	if user == uuid.Nil {
		return nil
	}
	n, err := e.q.ClaimDelivery(ctx, store.ClaimDeliveryParams{EventID: id, Channel: channelEmail})
	if err != nil || n == 0 {
		return err // n == 0: already sent
	}
	addr, err := e.to.Email(ctx, user)
	if errors.Is(err, ErrNoAddress) {
		return nil
	}
	if err == nil {
		err = e.mail.Send(ctx, mail.Message{To: addr, Subject: subj, Body: text})
	}
	if err != nil {
		if rerr := e.q.ReleaseDelivery(context.WithoutCancel(ctx), store.ReleaseDeliveryParams{EventID: id, Channel: channelEmail}); rerr != nil {
			return errors.Join(err, rerr)
		}
		return fmt.Errorf("email notice: %w", err)
	}
	return nil
}

const footer = "\n\nYou can see the details and, where it applies, appeal in the Loop app under Account status.\n\nThis is an automatic message from Loop; replies are not read."

// notice renders the email for one event; a nil user means no email.
func notice(subject string, p payload) (uuid.UUID, string, string) {
	reason := strings.TrimSpace(p.Reason)
	because := ""
	if reason != "" {
		because = "\n\nReason: " + reason
	}
	switch subject {
	case events.SubjectAccountActioned:
		switch p.Action {
		case "strike":
			return p.UserID, "A strike was added to your Loop account", "Your account received a strike for breaking the Community Guidelines. A strike counts for 90 days; three strikes in 90 days suspend the account for 7 days." + because + footer
		case "restrict":
			return p.UserID, "Your Loop account is restricted", "Your account is restricted: for now you can't upload, comment, send messages or go LIVE." + because + footer
		case "suspend":
			return p.UserID, "Your Loop account is suspended", "Your account is suspended for breaking the Community Guidelines. While it is suspended you can only see your account status and contact support." + because + footer
		case "ban":
			return p.UserID, "Your Loop account is banned", "Your account is banned for breaking the Community Guidelines." + because + footer
		case "reinstate":
			return p.UserID, "Your Loop account is restored", "Your account is back in good standing and you can use Loop as usual." + footer
		}
	case events.SubjectContentRemoved:
		return p.CreatorID, "Your video was removed from Loop", "One of your videos was removed for breaking the Community Guidelines." + because + footer
	case events.SubjectAppealDecided:
		switch p.Status {
		case "overturned":
			return p.UserID, "Your Loop appeal was accepted", "A moderator reviewed your appeal and reversed the decision." + footer
		case "upheld":
			return p.UserID, "Your Loop appeal was decided", "A moderator reviewed your appeal and kept the decision." + footer
		}
	}
	return uuid.Nil, "", ""
}
