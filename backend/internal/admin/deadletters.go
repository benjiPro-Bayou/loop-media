package admin

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/benjipro-bayou/loop-media/backend/internal/audit"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// Dead letters (ADR 0027): events a consumer gave up on, kept so an
// administrator can see why and replay them once the cause is fixed.

// Dead-letter states.
const (
	DeadLetterOpen      = "open"
	DeadLetterReplayed  = "replayed"
	DeadLetterDismissed = "dismissed"
)

// DeadLetter is one stored dead letter.
type DeadLetter struct {
	ID            uuid.UUID
	Consumer      string
	Subject       string
	EventID       uuid.UUID
	Payload       json.RawMessage
	Error         string
	Deliveries    int
	Failures      int
	FirstFailedAt time.Time
	LastFailedAt  time.Time
	Status        string
	ResolvedBy    *uuid.UUID
	ResolvedAt    *time.Time
}

// DeadLetterFilter selects dead letters; empty fields match everything.
type DeadLetterFilter struct {
	Status   string
	Consumer string
	After    *httpx.Cursor
	Limit    int
}

// DeadLetters stores, lists and replays dead letters.
type DeadLetters interface {
	// Handle is the dead-letters consumer's handler (no principal).
	Handle(ctx context.Context, id uuid.UUID, subject string, body []byte) error
	List(ctx context.Context, f DeadLetterFilter) (httpx.Page[DeadLetter], error)
	Replay(ctx context.Context, id uuid.UUID) (DeadLetter, error)
	Dismiss(ctx context.Context, id uuid.UUID) (DeadLetter, error)
}

// NewDeadLetters returns the Postgres-backed DeadLetters. js may be nil
// in tests that never replay.
func NewDeadLetters(pool *pgxpool.Pool, js jetstream.JetStream, stepUp authz.StepUpPolicy) DeadLetters {
	return &deadLetters{pool: pool, js: js, stepUp: stepUp}
}

type deadLetters struct {
	pool   *pgxpool.Pool
	js     jetstream.JetStream
	stepUp authz.StepUpPolicy
}

var consumerRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)

func (d *deadLetters) Handle(ctx context.Context, _ uuid.UUID, _ string, body []byte) error {
	var m events.DeadLetter
	if err := json.Unmarshal(body, &m); err != nil || !consumerRe.MatchString(m.Consumer) || m.Subject == "" || len(m.Subject) > 200 || m.EventID == uuid.Nil || len(m.Payload) == 0 {
		return nil // malformed: skip
	}
	if m.Deliveries < 1 {
		m.Deliveries = 1
	}
	if m.FailedAt.IsZero() {
		m.FailedAt = time.Now().UTC()
	}
	// A replay that fails again reopens the row; redelivery of the same
	// dead letter (same failed_at) changes nothing.
	_, err := d.pool.Exec(ctx, `INSERT INTO platform.dead_letters
		(id, consumer, subject, event_id, payload, error, deliveries, first_failed_at, last_failed_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8)
		ON CONFLICT (consumer, event_id) DO UPDATE SET
			error = EXCLUDED.error, deliveries = EXCLUDED.deliveries, payload = EXCLUDED.payload,
			failures = platform.dead_letters.failures + 1, last_failed_at = EXCLUDED.last_failed_at,
			status = 'open', resolved_by = NULL, resolved_at = NULL
		WHERE platform.dead_letters.last_failed_at < EXCLUDED.last_failed_at`,
		uuid.New(), m.Consumer, m.Subject, m.EventID, []byte(m.Payload), m.Error, m.Deliveries, m.FailedAt)
	return err
}

func (d *deadLetters) authorize(ctx context.Context) (authz.Principal, error) {
	p, err := authz.RequireRole(ctx, authz.RoleAdmin)
	if err != nil {
		return p, err
	}
	return p, d.stepUp.Check(p)
}

const deadLetterCols = `id, consumer, subject, event_id, payload, error, deliveries, failures,
	first_failed_at, last_failed_at, status, resolved_by, resolved_at`

func scanDeadLetter(r pgx.Row) (DeadLetter, error) {
	var x DeadLetter
	var payload []byte
	err := r.Scan(&x.ID, &x.Consumer, &x.Subject, &x.EventID, &payload, &x.Error, &x.Deliveries, &x.Failures,
		&x.FirstFailedAt, &x.LastFailedAt, &x.Status, &x.ResolvedBy, &x.ResolvedAt)
	x.Payload = payload
	return x, err
}

func (d *deadLetters) List(ctx context.Context, f DeadLetterFilter) (httpx.Page[DeadLetter], error) {
	if _, err := d.authorize(ctx); err != nil {
		return httpx.Page[DeadLetter]{}, err
	}
	if f.Consumer != "" && !consumerRe.MatchString(f.Consumer) {
		return httpx.Page[DeadLetter]{}, httpx.Validation("", httpx.FieldError{Field: "consumer", Message: "is not a consumer name"})
	}
	var at *time.Time
	var id *uuid.UUID
	if f.After != nil {
		at, id = &f.After.At, &f.After.ID
	}
	rows, err := d.pool.Query(ctx, `SELECT `+deadLetterCols+` FROM platform.dead_letters
		WHERE ($1 = '' OR status = $1) AND ($2 = '' OR consumer = $2)
		  AND ($3::timestamptz IS NULL OR (last_failed_at, id) < ($3, $4::uuid))
		ORDER BY last_failed_at DESC, id DESC LIMIT $5`,
		f.Status, f.Consumer, at, id, httpx.RowLimit(f.Limit))
	if err != nil {
		return httpx.Page[DeadLetter]{}, err
	}
	defer rows.Close()
	var out []DeadLetter
	for rows.Next() {
		x, err := scanDeadLetter(rows)
		if err != nil {
			return httpx.Page[DeadLetter]{}, err
		}
		out = append(out, x)
	}
	if err := rows.Err(); err != nil {
		return httpx.Page[DeadLetter]{}, err
	}
	return httpx.BuildPage(out, f.Limit, func(x DeadLetter) httpx.Cursor { return httpx.Cursor{At: x.LastFailedAt, ID: x.ID} }), nil
}

// resolve moves an open dead letter to status inside a transaction,
// audits it, and runs before (the replay publish) before committing.
func (d *deadLetters) resolve(ctx context.Context, id uuid.UUID, status, action string, before func(DeadLetter) error) (DeadLetter, error) {
	p, err := d.authorize(ctx)
	if err != nil {
		return DeadLetter{}, err
	}
	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return DeadLetter{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	x, err := scanDeadLetter(tx.QueryRow(ctx, `SELECT `+deadLetterCols+` FROM platform.dead_letters WHERE id = $1 FOR UPDATE`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return DeadLetter{}, httpx.NotFound("No dead letter with this id.")
	}
	if err != nil {
		return DeadLetter{}, err
	}
	if x.Status != DeadLetterOpen {
		return DeadLetter{}, httpx.Unprocessable("dead-letter-resolved", "Dead letter already resolved", "This dead letter was already "+x.Status+".")
	}
	now := time.Now().UTC()
	x.Status, x.ResolvedBy, x.ResolvedAt = status, &p.UserID, &now
	if _, err := tx.Exec(ctx, `UPDATE platform.dead_letters SET status = $2, resolved_by = $3, resolved_at = $4 WHERE id = $1`,
		id, status, p.UserID, now); err != nil {
		return DeadLetter{}, err
	}
	if err := audit.Record(ctx, tx, audit.Entry{ActorID: p.UserID, Action: action, SubjectType: "dead_letter", SubjectID: id,
		Details: map[string]any{"consumer": x.Consumer, "subject": x.Subject, "event_id": x.EventID.String()}}); err != nil {
		return DeadLetter{}, err
	}
	if before != nil {
		if err := before(x); err != nil {
			return DeadLetter{}, err
		}
	}
	return x, tx.Commit(ctx)
}

func (d *deadLetters) Replay(ctx context.Context, id uuid.UUID) (DeadLetter, error) {
	return d.resolve(ctx, id, DeadLetterReplayed, "dead_letter.replayed", func(x DeadLetter) error {
		if d.js == nil {
			return httpx.Unavailable("events-unavailable", "Events not connected", "This server has no connection to the event stream.")
		}
		// Published before the commit: if the commit then fails the
		// event runs once more, which idempotent handlers allow.
		_, err := events.Replay(ctx, d.js, x.Consumer, x.Subject, x.EventID, x.Payload)
		return err
	})
}

func (d *deadLetters) Dismiss(ctx context.Context, id uuid.UUID) (DeadLetter, error) {
	return d.resolve(ctx, id, DeadLetterDismissed, "dead_letter.dismissed", nil)
}
