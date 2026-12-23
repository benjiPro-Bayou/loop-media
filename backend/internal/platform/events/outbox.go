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
	SubjectCommentGifted   = "comment.gifted"
	SubjectPayoutRequested = "payout.requested"
	SubjectPayoutApproved  = "payout.approved"
	SubjectUserFollowed    = "user.followed"
	SubjectFollowRequested = "follow.requested" // a private account is asked (ADR 0063)
	SubjectVideoLiked      = "video.liked"
	SubjectReportCreated   = "report.created"
	SubjectReportDecided   = "report.decided"
	SubjectMessageSent     = "message.sent"
	SubjectUserCreated     = "user.created"
	SubjectUserErased      = "user.erased" // a deleted account is gone (ADR 0066)
	SubjectVideoPublished  = "video.published"
	SubjectTicketReplied   = "ticket.replied"
	SubjectVideoRemoved    = "video.removed"
	SubjectVideoRestored   = "video.restored" // a moderator put it back (ADR 0067)
	SubjectVideoRejected   = "video.rejected"
	SubjectLiveStarted     = "live.started"
	SubjectLiveEnded       = "live.ended"
	// Trust and safety outcomes the affected user hears about (ADR 0023).
	SubjectAccountActioned = "account.actioned"
	SubjectContentRemoved  = "content.removed"
	SubjectAppealDecided   = "appeal.decided"
	// SubjectSafetyMatched: an upload matched a child-abuse hash list; the
	// moderation module opens a hotline case (ADR 0054).
	SubjectSafetyMatched = "safety.matched"
	// SubjectVideoHeld: automated moderation took a published video out
	// of view for review (ADR 0057).
	SubjectVideoHeld = "video.held"
	// LIVE battles (ADR 0058).
	SubjectBattleStarted = "battle.started"
	SubjectBattleEnded   = "battle.ended"
)

// Subjects published by media-worker straight to JetStream (it has no
// database, so no outbox); core-api consumes them (ADR 0015).
const (
	SubjectMediaTranscoded = "media.transcoded"
	SubjectMediaRejected   = "media.rejected"
)

// MediaTranscoded is the media.transcoded payload: the HLS renditions and
// thumbnail are under Prefix in the media bucket.
type MediaTranscoded struct {
	VideoID    uuid.UUID `json:"video_id"`
	Prefix     string    `json:"prefix"`
	DurationMS int32     `json:"duration_ms"`
	Width      int32     `json:"width"`
	Height     int32     `json:"height"`
	// AudioKey is <prefix>/audio.m4a when the video has sound (ADR 0041).
	AudioKey string `json:"audio_key,omitempty"`
	// Labels are the visual classifier's top scores (ADR 0057), e.g.
	// {"nudity": 0.91}; empty when no classifier ran.
	Labels map[string]float64 `json:"labels,omitempty"`
}

// Reasons a media.rejected carries.
const (
	RejectInfected   = "infected"   // the scanner found malware
	RejectUnreadable = "unreadable" // not a video FFmpeg can decode
	RejectTooLong    = "too_long"   // longer than the media worker's limit
	// RejectBlocked: the upload matched a known child-abuse hash list
	// (ADR 0054). The creator is told only that it cannot be published.
	RejectBlocked = "blocked"
)

// MediaRejected is the media.rejected payload.
type MediaRejected struct {
	VideoID uuid.UUID `json:"video_id"`
	Reason  string    `json:"reason"`
	// Match describes a hash-list hit (RejectBlocked only).
	Match *SafetyMatch `json:"match,omitempty"`
}

// SafetyMatch is a hash-list hit (ADR 0054): which list, how the upload
// matched, and where in the video.
type SafetyMatch struct {
	Source   string `json:"source"`
	Kind     string `json:"kind"` // pdq or md5
	Distance int    `json:"distance"`
	FrameMS  int32  `json:"frame_ms"`
}

// ResultID is the Nats-Msg-Id of a media result, the same on every retry
// for one video and outcome, so JetStream stores a retried result once.
func ResultID(videoID uuid.UUID, subject string) uuid.UUID {
	return uuid.NewSHA1(videoID, []byte(subject))
}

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
		`INSERT INTO platform.outbox (id, subject, payload, created_at, trace_context) VALUES ($1, $2, $3, $4, $5)`,
		id, e.Subject, body, time.Now().UTC(), traceparent(ctx))
	return id, err
}
