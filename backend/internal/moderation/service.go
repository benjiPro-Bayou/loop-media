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
	"github.com/benjipro-bayou/loop-media/backend/internal/moderation/rules"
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
	// Get returns one report. Moderators only.
	Get(ctx context.Context, id uuid.UUID) (Report, error)
	// Comment is a reported comment as moderators see it, deleted or not
	// (ADR 0059). Moderators only.
	Comment(ctx context.Context, id uuid.UUID) (social.ReviewComment, error)
	// ForTarget lists every report on a target, newest first. Moderators only.
	ForTarget(ctx context.Context, target uuid.UUID, after *httpx.Cursor, limit int) (httpx.Page[Report], error)
	// Stats summarises the review queue. Moderators only.
	Stats(ctx context.Context, now time.Time) (Stats, error)

	// Account is an account's enforcement record. Moderators only.
	Account(ctx context.Context, userID uuid.UUID) (Account, error)
	// Act restricts, suspends, bans, reinstates or strikes an account.
	// Moderators only; audited.
	Act(ctx context.Context, userID uuid.UUID, in NewAccountAction) (Account, error)
	// Accounts lists accounts in one standing, most recently changed first.
	Accounts(ctx context.Context, status string, after *httpx.Cursor, limit int) (httpx.Page[StandingEntry], error)
	// StandingCounts counts accounts in each standing.
	StandingCounts(ctx context.Context) (map[string]int64, error)
	// Standings returns the standing of each account that is not in good
	// standing.
	Standings(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]authz.Standing, error)
	// ReportCounts counts reports on each target.
	ReportCounts(ctx context.Context, targets []uuid.UUID) (map[uuid.UUID]int64, error)
	// TakeDown and Restore remove or restore a video from the staff content
	// list, with a reason; audited.
	TakeDown(ctx context.Context, videoID uuid.UUID, reason string, strike *bool) (content.Video, error)
	Restore(ctx context.Context, videoID uuid.UUID, reason string) (content.Video, error)
	// RemovePhoto takes down an account's profile photo; audited.
	RemovePhoto(ctx context.Context, userID uuid.UUID, reason string) error

	// MyStatus is the caller's standing, strikes, removed videos and
	// appeals (ADR 0023). Allowed for suspended and banned accounts.
	MyStatus(ctx context.Context) (AccountStatus, error)
	// FileAppeal appeals a removed video of the caller's (videoID) or the
	// standing on the caller's account. A second appeal on the same target
	// while one is open returns the open one (created = false).
	FileAppeal(ctx context.Context, targetType string, videoID uuid.UUID, statement string) (a Appeal, created bool, err error)
	// AppealQueue lists appeals in a status, oldest first, or (mine) the
	// caller's decisions, newest first. Moderators only.
	AppealQueue(ctx context.Context, status string, mine bool, after *httpx.Cursor, limit int) (httpx.Page[Appeal], error)
	// GetAppeal returns an appeal with its context. Moderators only.
	GetAppeal(ctx context.Context, id uuid.UUID) (AppealContext, error)
	// DecideAppeal overturns, upholds or escalates an appeal. Not by the
	// moderator who took the action. Moderators only; audited.
	DecideAppeal(ctx context.Context, id uuid.UUID, outcome, note string) (Appeal, error)
	// AppealStats summarises the appeals queue. Moderators only.
	AppealStats(ctx context.Context, now time.Time) (AppealStats, error)
	// SafetyCases lists child-safety cases by status, newest first
	// (moderator, step-up MFA; ADR 0054).
	SafetyCases(ctx context.Context, status string, after *httpx.Cursor, limit int) (httpx.Page[SafetyCase], error)
	// DecideSafetyCase records the hotline report or dismisses a false match.
	DecideSafetyCase(ctx context.Context, id uuid.UUID, d SafetyDecision) (SafetyCase, error)
}

// SLA is the review target from report to decision (design: "actioned
// within 4h"; open question OQ-T1 until policy confirms it).
const SLA = 4 * time.Hour

// Stats is the Trust and Safety overview.
type Stats struct {
	Open, BreachingSLA, Received24h, Decided24h int64
	// MedianToDecision24h is nil when nothing was decided in the window.
	MedianToDecision24h *time.Duration
	OpenByReason        []ReasonCount
	// Hourly holds the last 24 hours, oldest first.
	Hourly []HourCount
}

// ReasonCount is the number of open reports with one reason.
type ReasonCount struct {
	Reason string
	Count  int64
}

// HourCount is reports received and decided in one hour.
type HourCount struct {
	Hour              time.Time
	Received, Decided int64
}

// New returns the PostgreSQL-backed service.
// standing may be nil; Act then has no cache to clear.
func New(pool *pgxpool.Pool, videos content.Service, people users.Service, soc social.Service, stepUp authz.StepUpPolicy, standing *StandingCache) Service {
	return &service{pool: pool, q: store.New(pool), videos: videos, users: people, social: soc, stepUp: stepUp, standing: standing}
}

type service struct {
	pool   *pgxpool.Pool
	q      *store.Queries
	videos content.Service
	users  users.Service
	social social.Service
	stepUp authz.StepUpPolicy
	// standing is the request-time cache that Act clears.
	standing *StandingCache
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
		// Reports from the safety filter have no person to tell.
		if r.ReporterID == rules.SystemReporter {
			out = toReport(r)
			return nil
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
	// A held video (new-account hold) is published once cleared.
	if out.Status == StatusNoViolation && out.TargetType == TargetVideo {
		if _, err := s.videos.Release(ctx, out.TargetID); err != nil {
			return Report{}, err
		}
	}
	if out.Status == StatusActionTaken && out.TargetType == TargetComment {
		if err := s.social.TakeDownComment(ctx, out.TargetID); err != nil {
			return Report{}, err
		}
	}
	if out.Status == StatusActionTaken && out.TargetType == TargetVideo {
		v, err := s.videos.Remove(ctx, out.TargetID)
		if err != nil {
			return Report{}, err
		}
		strike := StrikeByDefault(out.Reason)
		if err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error { return s.recordRemoval(ctx, tx, p.UserID, v, out.Reason, strike) }); err != nil {
			return Report{}, err
		}
		s.standing.forget(v.CreatorID)
	}
	return out, nil
}

func (s *service) Get(ctx context.Context, id uuid.UUID) (Report, error) {
	if _, err := s.authorizeModerator(ctx); err != nil {
		return Report{}, err
	}
	r, err := s.q.GetReport(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Report{}, httpx.NotFound("")
	}
	if err != nil {
		return Report{}, err
	}
	return toReport(r), nil
}

func (s *service) Comment(ctx context.Context, id uuid.UUID) (social.ReviewComment, error) {
	if _, err := s.authorizeModerator(ctx); err != nil {
		return social.ReviewComment{}, err
	}
	return s.social.ReviewComment(ctx, id)
}

func (s *service) ForTarget(ctx context.Context, target uuid.UUID, after *httpx.Cursor, limit int) (httpx.Page[Report], error) {
	if _, err := s.authorizeModerator(ctx); err != nil {
		return httpx.Page[Report]{}, err
	}
	arg := store.ListReportsByTargetParams{TargetID: target, RowLimit: httpx.RowLimit(limit)}
	if after != nil {
		arg.AfterAt = &after.At
		arg.AfterID = uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.q.ListReportsByTarget(ctx, arg)
	if err != nil {
		return httpx.Page[Report]{}, err
	}
	return page(rows, limit), nil
}

func (s *service) Stats(ctx context.Context, now time.Time) (Stats, error) {
	if _, err := s.authorizeModerator(ctx); err != nil {
		return Stats{}, err
	}
	now = now.UTC()
	// 24 whole hours ending with the current one.
	first := now.Truncate(time.Hour).Add(-23 * time.Hour)
	since := now.Add(-24 * time.Hour)
	t, err := s.q.ReportTotals(ctx, store.ReportTotalsParams{SlaCutoff: now.Add(-SLA), Since: since})
	if err != nil {
		return Stats{}, err
	}
	out := Stats{Open: t.Open, BreachingSLA: t.Breaching, Received24h: t.Received, Decided24h: t.Decided}
	if t.MedianSeconds >= 0 {
		d := time.Duration(t.MedianSeconds * float64(time.Second))
		out.MedianToDecision24h = &d
	}
	reasons, err := s.q.OpenReportsByReason(ctx)
	if err != nil {
		return Stats{}, err
	}
	for _, r := range reasons {
		out.OpenByReason = append(out.OpenByReason, ReasonCount{Reason: r.Reason, Count: r.N})
	}
	recv, err := s.q.ReportsReceivedHourly(ctx, first)
	if err != nil {
		return Stats{}, err
	}
	dec, err := s.q.ReportsDecidedHourly(ctx, &first)
	if err != nil {
		return Stats{}, err
	}
	out.Hourly = hourly(first, recv, dec)
	return out, nil
}

// hourly lays the sparse per-hour counts onto 24 consecutive hours.
func hourly(first time.Time, recv []store.ReportsReceivedHourlyRow, dec []store.ReportsDecidedHourlyRow) []HourCount {
	out := make([]HourCount, 24)
	for i := range out {
		out[i].Hour = first.Add(time.Duration(i) * time.Hour)
	}
	slot := func(h time.Time) int {
		i := int(h.UTC().Sub(first) / time.Hour)
		if i < 0 || i >= len(out) {
			return -1
		}
		return i
	}
	for _, r := range recv {
		if i := slot(r.Hour); i >= 0 {
			out[i].Received += r.N
		}
	}
	for _, r := range dec {
		if i := slot(r.Hour); i >= 0 {
			out[i].Decided += r.N
		}
	}
	return out
}
