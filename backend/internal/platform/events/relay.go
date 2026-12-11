package events

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

// Stream is the JetStream stream every core-api event goes to. Subjects
// are "loop." plus the event subject, for example loop.user.followed.
const (
	Stream        = "LOOP"
	SubjectPrefix = "loop."
)

// EnsureStream creates or updates the LOOP stream. Events are kept for
// 7 days, so a consumer that was down can catch up; the de-duplication
// window covers relay retries after a crash between publish and commit.
func EnsureStream(ctx context.Context, js jetstream.JetStream) (jetstream.Stream, error) {
	return js.CreateOrUpdateStream(ctx, jetstream.StreamConfig{
		Name:       Stream,
		Subjects:   []string{SubjectPrefix + ">"},
		Storage:    jetstream.FileStorage,
		MaxAge:     7 * 24 * time.Hour,
		Duplicates: 10 * time.Minute,
	})
}

// Relay publishes committed outbox rows to JetStream, oldest first, and
// marks them sent. Several relays may run: rows are claimed with SKIP
// LOCKED. Each message carries the row ID as Nats-Msg-Id, so a row
// published twice (crash before the UPDATE commits) is stored once.
type Relay struct {
	Pool     *pgxpool.Pool
	JS       jetstream.JetStream
	Batch    int           // rows per transaction; default 100
	Interval time.Duration // pause when the outbox is empty; default 500ms
}

// Run relays until ctx ends.
func (r *Relay) Run(ctx context.Context) {
	interval := r.Interval
	if interval <= 0 {
		interval = 500 * time.Millisecond
	}
	for {
		n, err := r.Once(ctx)
		if err != nil && ctx.Err() == nil {
			slog.Error("outbox relay", "err", err)
		}
		if n > 0 && err == nil {
			continue // more may be waiting
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}

// Once relays one batch and returns how many rows it sent.
func (r *Relay) Once(ctx context.Context) (int, error) {
	batch := r.Batch
	if batch <= 0 {
		batch = 100
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `SELECT id, subject, payload, trace_context FROM platform.outbox
		WHERE sent_at IS NULL ORDER BY created_at, id LIMIT $1 FOR UPDATE SKIP LOCKED`, batch)
	if err != nil {
		return 0, err
	}
	type row struct {
		id      uuid.UUID
		subject string
		payload []byte
		trace   string
	}
	var todo []row
	for rows.Next() {
		var x row
		if err := rows.Scan(&x.id, &x.subject, &x.payload, &x.trace); err != nil {
			rows.Close()
			return 0, err
		}
		todo = append(todo, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if len(todo) == 0 {
		return 0, nil
	}
	sent := make([]uuid.UUID, 0, len(todo))
	var pubErr error
	for _, x := range todo {
		msg := &nats.Msg{Subject: SubjectPrefix + x.subject, Data: x.payload, Header: nats.Header{}}
		msg.Header.Set(jetstream.MsgIDHeader, x.id.String())
		if x.trace != "" {
			msg.Header.Set(TraceHeader, x.trace)
		}
		if _, err := r.JS.PublishMsg(ctx, msg); err != nil {
			pubErr = err
			break // keep order: stop at the first failure
		}
		sent = append(sent, x.id)
	}
	if len(sent) > 0 {
		if _, err := tx.Exec(ctx, `UPDATE platform.outbox SET sent_at = now() WHERE id = ANY($1)`, sent); err != nil {
			return 0, err
		}
		if err := tx.Commit(ctx); err != nil {
			return 0, err
		}
	}
	return len(sent), pubErr
}

// ErrStopped is returned by consumers when their context ends.
var ErrStopped = errors.New("events: stopped")

// Handler processes one event. id is the outbox row ID (stable across
// redeliveries), subject is without the "loop." prefix. Returning an error
// redelivers the message later.
type Handler func(ctx context.Context, id uuid.UUID, subject string, payload []byte) error

// Consume runs a durable consumer on the LOOP stream for the given event
// subjects until ctx ends. Handlers must be idempotent: delivery is at
// least once, and an administrator can replay a dead letter.
//
// A message whose handler still fails on its MaxDeliver-th delivery is
// published as a dead letter (DeadLetterPrefix + durable) and terminated,
// so the admin portal can show it and replay it to this consumer alone
// (ReplayPrefix + durable + "." + subject, ADR 0027).
func Consume(ctx context.Context, js jetstream.JetStream, durable string, subjects []string, h Handler) error {
	return ConsumeWith(ctx, js, durable, subjects, h, Options{})
}

// Options tune a consumer; zero values mean MaxDeliver and RetryDelay.
// Only tests change them.
type Options struct {
	MaxDeliver int
	RetryDelay time.Duration
	// NewOnly starts a new consumer at the next event instead of the start
	// of the stream, for consumers whose effects reach people (email, push):
	// adding one must not send notices for old events.
	NewOnly bool
}

// ConsumeWith is Consume with options.
func ConsumeWith(ctx context.Context, js jetstream.JetStream, durable string, subjects []string, h Handler, o Options) error {
	if o.MaxDeliver <= 0 {
		o.MaxDeliver = MaxDeliver
	}
	if o.RetryDelay <= 0 {
		o.RetryDelay = RetryDelay
	}
	filters := make([]string, 0, len(subjects)+1)
	for _, s := range subjects {
		filters = append(filters, SubjectPrefix+s)
	}
	replay := ReplayPrefix + durable + "."
	if durable != DeadLetterConsumer {
		filters = append(filters, replay+">")
	}
	deliver := jetstream.DeliverAllPolicy
	if o.NewOnly {
		deliver = jetstream.DeliverNewPolicy
	}
	c, err := js.CreateOrUpdateConsumer(ctx, Stream, jetstream.ConsumerConfig{
		Durable:        durable,
		DeliverPolicy:  deliver,
		FilterSubjects: filters,
		AckPolicy:      jetstream.AckExplicitPolicy,
		AckWait:        30 * time.Second,
		MaxDeliver:     o.MaxDeliver,
		BackOff:        nil,
	})
	if err != nil {
		return err
	}
	cc, err := c.Consume(func(m jetstream.Msg) {
		subject, id, ok := parseDelivery(m.Subject(), m.Headers(), replay)
		if !ok {
			slog.Error("event without a valid event id; dropped", "subject", m.Subject())
			_ = m.Term()
			return
		}
		// Long handlers (transcoding) keep the message theirs by telling
		// JetStream they are still working, well inside AckWait.
		done := make(chan struct{})
		go func() {
			t := time.NewTicker(10 * time.Second)
			defer t.Stop()
			for {
				select {
				case <-done:
					return
				case <-t.C:
					_ = m.InProgress()
				}
			}
		}()
		hctx, span := consumeSpan(ctx, m.Headers(), durable, subject)
		err := h(hctx, id, subject, m.Data())
		endSpan(span, err)
		close(done)
		if err == nil {
			_ = m.Ack()
			return
		}
		var deliveries uint64 = 1
		if md, mdErr := m.Metadata(); mdErr == nil {
			deliveries = md.NumDelivered
		}
		slog.Error("event handler", "consumer", durable, "subject", subject, "id", id, "delivery", deliveries, "err", err)
		if deliveries < uint64(o.MaxDeliver) || durable == DeadLetterConsumer { // #nosec G115 -- MaxDeliver > 0
			_ = m.NakWithDelay(o.RetryDelay)
			return
		}
		dl := DeadLetter{Consumer: durable, Subject: subject, EventID: id, Payload: m.Data(), Error: clipError(err.Error()), Deliveries: int(deliveries), FailedAt: time.Now().UTC()}
		if pubErr := PublishDeadLetter(ctx, js, dl); pubErr != nil {
			// Keep the message: JetStream stops at MaxDeliver, and the
			// failure is in the logs. Nothing is lost from the stream.
			slog.Error("dead letter not published", "consumer", durable, "id", id, "err", pubErr)
			_ = m.NakWithDelay(o.RetryDelay)
			return
		}
		_ = m.Term()
	})
	if err != nil {
		return err
	}
	<-ctx.Done()
	cc.Stop()
	return ErrStopped
}
