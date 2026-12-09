// Package events writes domain events to the transactional outbox. The
// relay (relay.go) publishes rows to NATS JetStream after commit,
// using the row ID as the JetStream Msg-Id for de-duplication.
package events

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Subjects published by core-api, as named on the communication flow board.
const (
	SubjectVideoUploaded   = "video.uploaded"
	SubjectCommentCreated  = "comment.created"
	SubjectPayoutRequested = "payout.requested"
	SubjectPayoutApproved  = "payout.approved"
	SubjectUserFollowed    = "user.followed"
	SubjectVideoLiked      = "video.liked"
	SubjectReportCreated   = "report.created"
	SubjectReportDecided   = "report.decided"
	SubjectMessageSent     = "message.sent"
	SubjectUserCreated     = "user.created"
	SubjectVideoPublished  = "video.published"
	SubjectVideoRemoved    = "video.removed"
)

// Event is one outbox row. Payloads carry IDs and the fields consumers
// need, never full PII.
type Event struct {
	Subject string
	Payload any
}

// Write inserts e into the outbox inside tx, so the event commits or
// rolls back with the business write.
func Write(ctx context.Context, tx pgx.Tx, e Event) (uuid.UUID, error) {
	id := uuid.New()
	body, err := json.Marshal(e.Payload)
	if err != nil {
		return uuid.Nil, err
	}
	_, err = tx.Exec(ctx,
		`INSERT INTO platform.outbox (id, subject, payload, created_at) VALUES ($1, $2, $3, $4)`,
		id, e.Subject, body, time.Now().UTC())
	return id, err
}
