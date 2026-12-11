package events

import (
	"context"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

// Dead letters and replay (ADR 0027).
const (
	// MaxDeliver is how many times a consumer tries an event before it
	// becomes a dead letter.
	MaxDeliver = 20
	// RetryDelay is the pause before a failed event is tried again.
	RetryDelay = 5 * time.Second
	// DeadLetterPrefix + consumer name is where dead letters are
	// published (inside the LOOP stream, so they are kept 7 days too).
	DeadLetterPrefix = SubjectPrefix + "deadletter."
	// ReplayPrefix + consumer + "." + event subject redelivers one event
	// to one consumer. Only that consumer's filter matches it.
	ReplayPrefix = SubjectPrefix + "replay."
	// EventIDHeader carries the original event ID on a replay, whose
	// Nats-Msg-Id must be new to get past de-duplication.
	EventIDHeader = "Loop-Event-Id"
	// DeadLetterConsumer is core-api's consumer that stores dead letters.
	// Its own failures are retried, never dead-lettered.
	DeadLetterConsumer = "dead-letters"
	// DeadLetterSubject is its filter (without the "loop." prefix).
	DeadLetterSubject = "deadletter.>"
	maxErrorBytes     = 2000
)

// DeadLetter is an event a consumer gave up on.
type DeadLetter struct {
	Consumer   string          `json:"consumer"`
	Subject    string          `json:"subject"`
	EventID    uuid.UUID       `json:"event_id"`
	Payload    json.RawMessage `json:"payload"`
	Error      string          `json:"error"`
	Deliveries int             `json:"deliveries"`
	FailedAt   time.Time       `json:"failed_at"`
}

// PublishDeadLetter stores d in the stream for the dead-letters consumer.
func PublishDeadLetter(ctx context.Context, js jetstream.JetStream, d DeadLetter) error {
	if !json.Valid(d.Payload) {
		// Event payloads are JSON; keep anything else readable as a string.
		raw, _ := json.Marshal(strings.ToValidUTF8(string(d.Payload), "�"))
		d.Payload = raw
	}
	body, err := json.Marshal(d)
	if err != nil {
		return err
	}
	msg := &nats.Msg{Subject: DeadLetterPrefix + d.Consumer, Data: body, Header: nats.Header{}}
	msg.Header.Set(jetstream.MsgIDHeader, uuid.NewString())
	_, err = js.PublishMsg(ctx, msg)
	return err
}

// Replay redelivers one event to one consumer. Handlers are idempotent,
// so replaying an event that did succeed changes nothing.
// It returns the replay's stream sequence.
func Replay(ctx context.Context, js jetstream.JetStream, consumer, subject string, eventID uuid.UUID, payload []byte) (uint64, error) {
	msg := &nats.Msg{Subject: ReplayPrefix + consumer + "." + subject, Data: payload, Header: nats.Header{}}
	msg.Header.Set(jetstream.MsgIDHeader, uuid.NewString())
	msg.Header.Set(EventIDHeader, eventID.String())
	ack, err := js.PublishMsg(ctx, msg)
	if err != nil {
		return 0, err
	}
	return ack.Sequence, nil
}

// parseDelivery returns the event subject (without "loop.") and event ID
// of a delivered message, for a normal event or a replay addressed to
// this consumer (replay = ReplayPrefix + durable + ".").
func parseDelivery(subject string, h nats.Header, replay string) (string, uuid.UUID, bool) {
	idText := h.Get(jetstream.MsgIDHeader)
	switch {
	case strings.HasPrefix(subject, replay):
		subject = subject[len(replay):]
		idText = h.Get(EventIDHeader)
	case strings.HasPrefix(subject, SubjectPrefix):
		subject = subject[len(SubjectPrefix):]
	default:
		return "", uuid.Nil, false
	}
	id, err := uuid.Parse(idText)
	if err != nil || subject == "" {
		return "", uuid.Nil, false
	}
	return subject, id, true
}

func clipError(s string) string {
	if len(s) <= maxErrorBytes {
		return s
	}
	s = s[:maxErrorBytes]
	for !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}
