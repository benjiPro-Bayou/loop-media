// Package moderation owns user reports and their review. Reporters see
// their own reports; moderators (role moderator, recent MFA login) review
// the queue and decide. A decision that takes action on a video removes it
// through the content module. Every decision is written to the audit log.
package moderation

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/audit"
	"github.com/benjipro-bayou/loop-media/backend/internal/content"
	"github.com/benjipro-bayou/loop-media/backend/internal/moderation/store"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/db"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
	"github.com/benjipro-bayou/loop-media/backend/internal/social"
	"github.com/benjipro-bayou/loop-media/backend/internal/users"
)

// Target types and statuses.
const (
	TargetVideo   = "video"
	TargetUser    = "user"
	TargetComment = "comment"

	StatusOpen        = "open"
	StatusActionTaken = "action_taken"
	StatusNoViolation = "no_violation"
)

// Limits on report text.
const (
	MaxReasonRunes  = 80
	MaxDetailsRunes = 300
	MaxNoteRunes    = 500
)

// Report is a user report.
type Report struct {
	ID           uuid.UUID
	ReporterID   uuid.UUID
	TargetType   string
	TargetID     uuid.UUID
	Reason       string
	SubReason    string
	Details      string
	AtMs         *int32
	Status       string
	DecisionNote string
	CreatedAt    time.Time
	DecidedAt    *time.Time
}

// NewReport is the input to Create.
type NewReport struct {
	TargetType string
	TargetID   uuid.UUID
	Reason     string
	SubReason  string
	Details    string
	AtMs       *int32
	// Block also blocks the reported user, or a reported video's creator.
	Block bool
}

// Service is the moderation module's public interface.
type Service interface {
	// Create files a report. A second report on the same target while the
	// first is open returns the open one.
	Create(ctx context.Context, in NewReport) (Report, error)
	// Mine lists the caller's reports, newest first.
	Mine(ctx context.Context, after *httpx.Cursor, limit int) (httpx.Page[Report], error)
	// Queue lists reports in a status, oldest first. Moderators only.
	Queue(ctx context.Context, status string, after *httpx.Cursor, limit int) (httpx.Page[Report], error)
	// Decide closes an open report. Moderators only.
	Decide(ctx context.Context, id uuid.UUID, status, note string) (Report, error)
}

// New returns the PostgreSQL-backed service.
func New(pool *pgxpool.Pool, videos content.Service, people users.Service, soc social.Service, stepUp authz.StepUpPolicy) Service {
	return &service{pool: pool, q: store.New(pool), videos: videos, users: people, social: soc, stepUp: stepUp}
}

type service struct {
	pool   *pgxpool.Pool
	q      *store.Queries
	videos content.Service
	users  users.Service
	social social.Service
	stepUp authz.StepUpPolicy
}

func toReport(r store.ModerationReport) Report {
	out := Report{ID: r.ID, ReporterID: r.ReporterID, TargetType: r.TargetType, TargetID: r.TargetID, Reason: r.Reason,
		SubReason: r.SubReason, Details: r.Details, Status: r.Status, DecisionNote: r.DecisionNote, CreatedAt: r.CreatedAt, DecidedAt: r.DecidedAt}
	if r.AtMs.Valid {
		v := r.AtMs.Int32
		out.AtMs = &v
	}
	return out
}

func clean(s string) string { return strings.TrimSpace(s) }

func (s *service) Create(ctx context.Context, in NewReport) (Report, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return Report{}, err
	}
	in.Reason, in.SubReason, in.Details = clean(in.Reason), clean(in.SubReason), clean(in.Details)
	var fields []httpx.FieldError
	if in.Reason == "" || utf8.RuneCountInString(in.Reason) > MaxReasonRunes {
		fields = append(fields, httpx.FieldError{Field: "reason", Message: "must be 1 to 80 characters"})
	}
	if utf8.RuneCountInString(in.SubReason) > MaxReasonRunes {
		fields = append(fields, httpx.FieldError{Field: "sub_reason", Message: "must be at most 80 characters"})
	}
	if utf8.RuneCountInString(in.Details) > MaxDetailsRunes {
		fields = append(fields, httpx.FieldError{Field: "details", Message: "must be at most 300 characters"})
	}
	if in.AtMs != nil && *in.AtMs < 0 {
		fields = append(fields, httpx.FieldError{Field: "at_ms", Message: "must not be negative"})
	}
	if len(fields) > 0 {
		return Report{}, httpx.Validation("", fields...)
	}
	if in.Block && in.TargetType == TargetComment {
		return Report{}, httpx.Unprocessable("cannot-block-comment", "Cannot block from a comment report", "only user and video reports can block")
	}
	// The target must exist and be visible to the reporter.
	blockID := in.TargetID
	switch in.TargetType {
	case TargetVideo:
		var v content.Video
		v, err = s.videos.Get(ctx, in.TargetID)
		blockID = v.CreatorID
	case TargetUser:
		if in.TargetID == p.UserID {
			return Report{}, httpx.Unprocessable("self-action", "Not allowed on yourself", "you cannot report yourself")
		}
		_, err = s.users.Get(ctx, in.TargetID)
	case TargetComment:
		err = s.social.CommentExists(ctx, in.TargetID)
	default:
		return Report{}, httpx.Validation("", httpx.FieldError{Field: "target_type", Message: "must be video, user or comment"})
	}
	if err != nil {
		return Report{}, err
	}
	at := pgtype.Int4{}
	if in.AtMs != nil {
		at = pgtype.Int4{Int32: *in.AtMs, Valid: true}
	}
	var out Report
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		r, err := q.InsertReport(ctx, store.InsertReportParams{ID: uuid.New(), ReporterID: p.UserID, TargetType: in.TargetType,
			TargetID: in.TargetID, Reason: in.Reason, SubReason: in.SubReason, Details: in.Details, AtMs: at})
		if errors.Is(err, pgx.ErrNoRows) {
			// Already reported and still open: return that report.
			r, err = q.OpenReportFor(ctx, store.OpenReportForParams{ReporterID: p.UserID, TargetType: in.TargetType, TargetID: in.TargetID})
			if err != nil {
				return err
			}
			out = toReport(r)
			return nil
		}
		if err != nil {
			return err
		}
		if _, err := events.Write(ctx, tx, events.Event{Subject: events.SubjectReportCreated, Payload: map[string]any{
			"report_id": r.ID, "target_type": r.TargetType, "target_id": r.TargetID, "reason": r.Reason,
		}}); err != nil {
			return err
		}
		out = toReport(r)
		return nil
	})
	if err != nil {
		return Report{}, err
	}
	if in.Block && blockID != p.UserID {
		if err := s.social.SetBlock(ctx, blockID, true); err != nil {
			return Report{}, err
		}
	}
	return out, nil
}

func (s *service) Mine(ctx context.Context, after *httpx.Cursor, limit int) (httpx.Page[Report], error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return httpx.Page[Report]{}, err
	}
	arg := store.ListReportsByReporterParams{ReporterID: p.UserID, RowLimit: httpx.RowLimit(limit)}
	if after != nil {
		arg.AfterAt = &after.At
		arg.AfterID = uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.q.ListReportsByReporter(ctx, arg)
	if err != nil {
		return httpx.Page[Report]{}, err
	}
	return page(rows, limit), nil
}

func page(rows []store.ModerationReport, limit int) httpx.Page[Report] {
	rs := make([]Report, len(rows))
	for i, r := range rows {
		rs[i] = toReport(r)
	}
	return httpx.BuildPage(rs, limit, func(r Report) httpx.Cursor { return httpx.Cursor{At: r.CreatedAt, ID: r.ID} })
}

// authorizeModerator checks role and step-up MFA in the service layer.
func (s *service) authorizeModerator(ctx context.Context) (authz.Principal, error) {
	p, err := authz.RequireRole(ctx, authz.RoleModerator)
	if err != nil {
		return p, err
	}
	return p, s.stepUp.Check(p)
}

func validStatus(st string) bool {
	return st == StatusOpen || st == StatusActionTaken || st == StatusNoViolation
}

func (s *service) Queue(ctx context.Context, status string, after *httpx.Cursor, limit int) (httpx.Page[Report], error) {
	if _, err := s.authorizeModerator(ctx); err != nil {
		return httpx.Page[Report]{}, err
	}
	if !validStatus(status) {
		return httpx.Page[Report]{}, httpx.Validation("", httpx.FieldError{Field: "status", Message: "must be open, action_taken or no_violation"})
	}
	arg := store.ListReportsByStatusParams{Status: status, RowLimit: httpx.RowLimit(limit)}
	if after != nil {
		arg.AfterAt = &after.At
		arg.AfterID = uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.q.ListReportsByStatus(ctx, arg)
	if err != nil {
		return httpx.Page[Report]{}, err
	}
	return page(rows, limit), nil
}

func (s *service) Decide(ctx context.Context, id uuid.UUID, status, note string) (Report, error) {
	p, err := s.authorizeModerator(ctx)
	if err != nil {
		return Report{}, err
	}
	note = clean(note)
	if status != StatusActionTaken && status != StatusNoViolation {
		return Report{}, httpx.Validation("", httpx.FieldError{Field: "status", Message: "must be action_taken or no_violation"})
	}
	if utf8.RuneCountInString(note) > MaxNoteRunes {
		return Report{}, httpx.Validation("", httpx.FieldError{Field: "note", Message: "must be at most 500 characters"})
	}
	var out Report
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		cur, err := q.GetReportForUpdate(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("")
		}
		if err != nil {
			return err
		}
		if cur.Status != StatusOpen {
			if cur.Status == status {
				out = toReport(cur) // repeat of the same decision
				return nil
			}
			return httpx.Conflict("this report was already decided")
		}
		r, err := q.DecideReport(ctx, store.DecideReportParams{ID: id, Status: status, DecidedBy: uuid.NullUUID{UUID: p.UserID, Valid: true}, DecisionNote: note})
		if err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Entry{ActorID: p.UserID, Action: "report.decided", SubjectType: "report", SubjectID: id,
			Details: map[string]any{"status": status, "target_type": r.TargetType, "target_id": r.TargetID.String()}}); err != nil {
			return err
		}
		if _, err := events.Write(ctx, tx, events.Event{Subject: events.SubjectReportDecided, Payload: map[string]any{
			"report_id": id, "status": status, "reporter_id": r.ReporterID,
		}}); err != nil {
			return err
		}
		out = toReport(r)
		return nil
	})
	if err != nil {
		return Report{}, err
	}
	if out.Status == StatusActionTaken && out.TargetType == TargetVideo {
		if _, err := s.videos.Remove(ctx, out.TargetID); err != nil {
			return Report{}, err
		}
	}
	return out, nil
}
