package audit

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// Event is one audit row as the admin trail shows it.
type Event struct {
	Seq         int64
	ID          uuid.UUID
	OccurredAt  time.Time
	ActorID     *uuid.UUID
	Action      string
	SubjectType string
	SubjectID   uuid.UUID
	Details     map[string]any
	Hash        string // hex
}

// Filter narrows the trail; zero values match everything.
type Filter struct {
	Action    string
	SubjectID uuid.UUID
}

// Trail reads the audit log for administrators.
type Trail struct {
	Pool   *pgxpool.Pool
	StepUp authz.StepUpPolicy
}

// List returns audit events newest first. Admin role and step-up MFA,
// checked here rather than only at the gateway.
func (t Trail) List(ctx context.Context, f Filter, after *httpx.Cursor, limit int) (httpx.Page[Event], error) {
	p, err := authz.RequireRole(ctx, authz.RoleAdmin)
	if err != nil {
		return httpx.Page[Event]{}, err
	}
	if err := t.StepUp.Check(p); err != nil {
		return httpx.Page[Event]{}, err
	}
	var afterAt *time.Time
	var afterID *uuid.UUID
	if after != nil {
		afterAt, afterID = &after.At, &after.ID
	}
	var action *string
	if f.Action != "" {
		action = &f.Action
	}
	var subject *uuid.UUID
	if f.SubjectID != uuid.Nil {
		subject = &f.SubjectID
	}
	rows, err := t.Pool.Query(ctx, `
		SELECT seq, id, occurred_at, actor_id, action, subject_type, subject_id, details, hash
		FROM audit.events
		WHERE ($1::text IS NULL OR action = $1)
		  AND ($2::uuid IS NULL OR subject_id = $2)
		  AND ($3::timestamptz IS NULL OR (occurred_at, id) < ($3, $4::uuid))
		ORDER BY occurred_at DESC, id DESC
		LIMIT $5`, action, subject, afterAt, afterID, httpx.RowLimit(limit))
	if err != nil {
		return httpx.Page[Event]{}, err
	}
	defer rows.Close()
	var out []Event
	for rows.Next() {
		var e Event
		var actor uuid.NullUUID
		var details []byte
		var hash []byte
		if err := rows.Scan(&e.Seq, &e.ID, &e.OccurredAt, &actor, &e.Action, &e.SubjectType, &e.SubjectID, &details, &hash); err != nil {
			return httpx.Page[Event]{}, err
		}
		if actor.Valid {
			a := actor.UUID
			e.ActorID = &a
		}
		if err := json.Unmarshal(details, &e.Details); err != nil {
			return httpx.Page[Event]{}, err
		}
		e.Hash = hex.EncodeToString(hash)
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return httpx.Page[Event]{}, err
	}
	return httpx.BuildPage(out, limit, func(e Event) httpx.Cursor { return httpx.Cursor{At: e.OccurredAt, ID: e.ID} }), nil
}
