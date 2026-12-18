package moderation

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/audit"
	"github.com/benjipro-bayou/loop-media/backend/internal/content"
	"github.com/benjipro-bayou/loop-media/backend/internal/moderation/store"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/db"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// Child-safety cases (ADR 0054). An upload that matches a known
// child-abuse hash list is never published; its creator is suspended
// until a moderator decides, and a case waits for trust and safety to
// report it to a hotline (or dismiss a false match).

// Safety case statuses.
const (
	SafetyOpen      = "open"
	SafetyReported  = "reported"
	SafetyDismissed = "dismissed"
)

// SafetyReason is the account-action reason of the automatic suspension.
const SafetyReason = "child_safety"

// SafetySubjects are the events SafetyHandler consumes.
var SafetySubjects = []string{events.SubjectSafetyMatched}

// SafetyCase is one hash-list match.
type SafetyCase struct {
	ID                       uuid.UUID
	VideoID, CreatorID       uuid.UUID
	Source, Kind             string
	Distance                 int
	FrameMS                  int32
	Status                   string
	Hotline, Reference, Note string
	DecidedBy                *uuid.UUID
	CreatedAt                time.Time
	DecidedAt                *time.Time
}

func toSafetyCase(r store.ModerationSafetyCase) SafetyCase {
	c := SafetyCase{ID: r.ID, VideoID: r.VideoID, CreatorID: r.CreatorID, Source: r.Source, Kind: r.Kind, Distance: int(r.Distance),
		FrameMS: r.FrameMs, Status: r.Status, Hotline: r.Hotline, Reference: r.Reference, Note: r.Note, CreatedAt: r.CreatedAt, DecidedAt: r.DecidedAt}
	if r.DecidedBy.Valid {
		c.DecidedBy = &r.DecidedBy.UUID
	}
	return c
}

// SafetyHandler opens a case for each safety.matched event and suspends
// the creator (banned accounts stay banned). Replays change nothing.
func SafetyHandler(pool *pgxpool.Pool) events.Handler {
	return func(ctx context.Context, _ uuid.UUID, _ string, body []byte) error {
		var m content.SafetyMatched
		if err := json.Unmarshal(body, &m); err != nil || m.VideoID == uuid.Nil || m.CreatorID == uuid.Nil {
			return nil
		}
		return db.InTx(ctx, pool, func(tx pgx.Tx) error {
			q := store.New(tx)
			kind := m.Kind
			if kind != "md5" {
				kind = "pdq"
			}
			n, err := q.InsertSafetyCase(ctx, store.InsertSafetyCaseParams{ID: uuid.New(), VideoID: m.VideoID, CreatorID: m.CreatorID,
				Source: truncate(m.Source, 80), Kind: kind, Distance: int32(min(max(m.Distance, 0), 256)), FrameMs: m.FrameMS}) // #nosec G115 -- clamped to 0..256
			if err != nil || n == 0 {
				return err
			}
			st, err := q.GetStanding(ctx, store.GetStandingParams{UserID: m.CreatorID, Now: time.Now()})
			switch {
			case err == nil && (st.Status == authz.StandingBanned || (st.Status == authz.StandingSuspended && st.Until == nil)):
				return nil
			case err != nil && !errors.Is(err, pgx.ErrNoRows):
				return err
			}
			a, err := q.InsertAccountAction(ctx, store.InsertAccountActionParams{ID: uuid.New(), UserID: m.CreatorID, Action: ActionSuspend,
				Reason: SafetyReason, ActorID: uuid.Nil})
			if err != nil {
				return err
			}
			if err := q.UpsertStanding(ctx, store.UpsertStandingParams{UserID: m.CreatorID, Status: authz.StandingSuspended, Reason: SafetyReason, ActionID: a.ID}); err != nil {
				return err
			}
			if err := audit.Record(ctx, tx, audit.Entry{ActorID: uuid.Nil, Action: "account." + ActionSuspend, SubjectType: "user", SubjectID: m.CreatorID,
				Details: map[string]any{"action": ActionSuspend, "reason": SafetyReason, "auto": true, "video_id": m.VideoID}}); err != nil {
				return err
			}
			_, err = events.Write(ctx, tx, events.Event{Subject: events.SubjectAccountActioned, Payload: map[string]any{
				"user_id": m.CreatorID, "action": ActionSuspend, "reason": SafetyReason,
			}})
			return err
		})
	}
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "list"
	}
	for utf8.RuneCountInString(s) > n {
		_, size := utf8.DecodeLastRuneInString(s)
		s = s[:len(s)-size]
	}
	return s
}

func (s *service) SafetyCases(ctx context.Context, status string, after *httpx.Cursor, limit int) (httpx.Page[SafetyCase], error) {
	if _, err := s.authorizeModerator(ctx); err != nil {
		return httpx.Page[SafetyCase]{}, err
	}
	if status == "" {
		status = SafetyOpen
	}
	if status != SafetyOpen && status != SafetyReported && status != SafetyDismissed {
		return httpx.Page[SafetyCase]{}, httpx.Validation("", httpx.FieldError{Field: "status", Message: "must be open, reported or dismissed"})
	}
	p := store.ListSafetyCasesParams{Status: status, RowLimit: int32(limit + 1)} // #nosec G115 -- page size is at most 100
	if after != nil {
		p.AfterAt, p.AfterID = &after.At, uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.q.ListSafetyCases(ctx, p)
	if err != nil {
		return httpx.Page[SafetyCase]{}, err
	}
	items := make([]SafetyCase, len(rows))
	for i, r := range rows {
		items[i] = toSafetyCase(r)
	}
	return httpx.BuildPage(items, limit, func(c SafetyCase) httpx.Cursor { return httpx.Cursor{At: c.CreatedAt, ID: c.ID} }), nil
}

// SafetyDecision closes a case: reported (hotline and reference required)
// or dismissed (note required).
type SafetyDecision struct {
	Status, Hotline, Reference, Note string
}

func (s *service) DecideSafetyCase(ctx context.Context, id uuid.UUID, d SafetyDecision) (SafetyCase, error) {
	p, err := s.authorizeModerator(ctx)
	if err != nil {
		return SafetyCase{}, err
	}
	d.Hotline, d.Reference, d.Note = clean(d.Hotline), clean(d.Reference), clean(d.Note)
	var fields []httpx.FieldError
	switch d.Status {
	case SafetyReported:
		if n := utf8.RuneCountInString(d.Hotline); n < 1 || n > 80 {
			fields = append(fields, httpx.FieldError{Field: "hotline", Message: "must be 1 to 80 characters"})
		}
		if n := utf8.RuneCountInString(d.Reference); n < 1 || n > 120 {
			fields = append(fields, httpx.FieldError{Field: "reference", Message: "must be the hotline's report number, 1 to 120 characters"})
		}
	case SafetyDismissed:
		if n := utf8.RuneCountInString(d.Note); n < 1 {
			fields = append(fields, httpx.FieldError{Field: "note", Message: "say why the match is false"})
		}
	default:
		fields = append(fields, httpx.FieldError{Field: "status", Message: "must be reported or dismissed"})
	}
	if utf8.RuneCountInString(d.Note) > MaxNoteRunes {
		fields = append(fields, httpx.FieldError{Field: "note", Message: "must be at most 500 characters"})
	}
	if len(fields) > 0 {
		return SafetyCase{}, httpx.Validation("", fields...)
	}
	var out SafetyCase
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		row, err := q.DecideSafetyCase(ctx, store.DecideSafetyCaseParams{ID: id, Status: d.Status, Hotline: d.Hotline, Reference: d.Reference,
			Note: d.Note, DecidedBy: uuid.NullUUID{UUID: p.UserID, Valid: true}})
		if errors.Is(err, pgx.ErrNoRows) {
			if _, gerr := q.GetSafetyCase(ctx, id); errors.Is(gerr, pgx.ErrNoRows) {
				return httpx.NotFound("")
			}
			return httpx.Conflict("this case is already closed")
		} else if err != nil {
			return err
		}
		out = toSafetyCase(row)
		return audit.Record(ctx, tx, audit.Entry{ActorID: p.UserID, Action: "safety_case." + d.Status, SubjectType: "video", SubjectID: row.VideoID,
			Details: map[string]any{"case_id": row.ID, "hotline": d.Hotline, "reference": d.Reference}})
	})
	return out, err
}
