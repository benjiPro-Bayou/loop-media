package moderation

import (
	"context"
	"errors"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benjipro-bayou/loop-media/backend/internal/audit"
	"github.com/benjipro-bayou/loop-media/backend/internal/moderation/store"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/db"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// Appeals (ADR 0023). A creator asks for a second review of a removed
// video or of the restriction, suspension or ban on their account. Another
// moderator (never the one who took the action) overturns it, upholds it,
// or escalates it to the policy team; an overturn restores the video or
// reinstates the account. The appellant is notified of the outcome.

// Appeal targets, statuses and outcomes.
const (
	AppealVideo   = "video"
	AppealAccount = "account"

	AppealPending    = "pending"
	AppealEscalated  = "escalated"
	AppealUpheld     = "upheld"
	AppealOverturned = "overturned"

	OutcomeOverturn = "overturn"
	OutcomeUphold   = "uphold"
	OutcomeEscalate = "escalate"

	MaxStatementRunes = 1000
)

// Appeal is one appeal.
type Appeal struct {
	ID             uuid.UUID
	AppellantID    uuid.UUID
	TargetType     string
	TargetID       uuid.UUID
	OriginalAction string // removed, restricted, suspended, banned
	OriginalReason string
	Statement      string
	Status         string
	DecisionNote   string
	CreatedAt      time.Time
	DecidedAt      *time.Time
}

// VideoRemoval is a video a moderator took down.
type VideoRemoval struct {
	VideoID   uuid.UUID
	Reason    string
	RemovedAt time.Time
}

// AccountStatus is what a user sees about moderation of their account.
type AccountStatus struct {
	Standing authz.Standing
	Strikes  int64
	Removed  []VideoRemoval
	Appeals  []Appeal
}

// AppealStats summarise the appeals queue.
type AppealStats struct {
	Pending, Escalated, Decided30d, Overturned30d int64
	// MedianToDecision30d is nil when nothing was decided in the window.
	MedianToDecision30d *time.Duration
}

// AppealContext is what a reviewer needs beside the appeal.
type AppealContext struct {
	Appeal Appeal
	// PreviousAppeals counts the appellant's other appeals.
	PreviousAppeals int64
	Standing        authz.Standing
	Strikes         int64
}

func toAppeal(a store.ModerationAppeal) Appeal {
	return Appeal{ID: a.ID, AppellantID: a.AppellantID, TargetType: a.TargetType, TargetID: a.TargetID, OriginalAction: a.OriginalAction,
		OriginalReason: a.OriginalReason, Statement: a.Statement, Status: a.Status, DecisionNote: a.DecisionNote,
		CreatedAt: a.CreatedAt, DecidedAt: a.DecidedAt}
}

func (s *service) MyStatus(ctx context.Context) (AccountStatus, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return AccountStatus{}, err
	}
	now := time.Now()
	out := AccountStatus{}
	st, err := s.q.GetStanding(ctx, store.GetStandingParams{UserID: p.UserID, Now: now})
	switch {
	case err == nil:
		out.Standing = toStanding(st)
	case !errors.Is(err, pgx.ErrNoRows):
		return AccountStatus{}, err
	}
	if out.Strikes, err = s.q.CountStrikesSince(ctx, store.CountStrikesSinceParams{UserID: p.UserID, Since: now.Add(-StrikeWindow)}); err != nil {
		return AccountStatus{}, err
	}
	removed, err := s.q.ListVideoRemovalsByCreator(ctx, store.ListVideoRemovalsByCreatorParams{CreatorID: p.UserID, RowLimit: 50})
	if err != nil {
		return AccountStatus{}, err
	}
	for _, r := range removed {
		out.Removed = append(out.Removed, VideoRemoval{VideoID: r.VideoID, Reason: r.Reason, RemovedAt: r.RemovedAt})
	}
	appeals, err := s.q.ListAppealsByAppellant(ctx, store.ListAppealsByAppellantParams{AppellantID: p.UserID, RowLimit: 50})
	if err != nil {
		return AccountStatus{}, err
	}
	for _, a := range appeals {
		out.Appeals = append(out.Appeals, toAppeal(a))
	}
	return out, nil
}

func (s *service) FileAppeal(ctx context.Context, targetType string, videoID uuid.UUID, statement string) (Appeal, bool, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return Appeal{}, false, err
	}
	statement = clean(statement)
	var fields []httpx.FieldError
	if n := utf8.RuneCountInString(statement); n < 1 || n > MaxStatementRunes {
		fields = append(fields, httpx.FieldError{Field: "statement", Message: "must be 1 to 1000 characters"})
	}
	if targetType != AppealVideo && targetType != AppealAccount {
		fields = append(fields, httpx.FieldError{Field: "target_type", Message: "must be video or account"})
	}
	if len(fields) > 0 {
		return Appeal{}, false, httpx.Validation("", fields...)
	}
	// Which target fields go together is a rule the schema can't state,
	// so a mismatch is a 422, like other business-rule refusals.
	if (targetType == AppealVideo) != (videoID != uuid.Nil) {
		return Appeal{}, false, httpx.Unprocessable("appeal-target", "Wrong appeal target", "Send video_id for a video appeal, and only then.")
	}
	arg := store.InsertAppealParams{ID: uuid.New(), AppellantID: p.UserID, TargetType: targetType, Statement: statement}
	var since time.Time
	if targetType == AppealVideo {
		r, err := s.q.GetVideoRemoval(ctx, videoID)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && r.CreatorID != p.UserID) {
			return Appeal{}, false, httpx.Unprocessable("nothing-to-appeal", "Nothing to appeal", "Only your own videos that a moderator removed can be appealed.")
		}
		if err != nil {
			return Appeal{}, false, err
		}
		arg.TargetID, arg.OriginalAction, arg.OriginalReason, arg.OriginalActor = videoID, "removed", r.Reason, r.ActorID
		since = r.RemovedAt
	} else {
		a, err := s.q.GetLatestStandingAction(ctx, p.UserID)
		if errors.Is(err, pgx.ErrNoRows) {
			return Appeal{}, false, httpx.Unprocessable("nothing-to-appeal", "Nothing to appeal", "Your account has no restriction, suspension or ban.")
		}
		if err != nil {
			return Appeal{}, false, err
		}
		status := map[string]string{ActionRestrict: authz.StandingRestricted, ActionSuspend: authz.StandingSuspended, ActionBan: authz.StandingBanned}[a.Action]
		arg.TargetID, arg.OriginalAction, arg.OriginalReason, arg.OriginalActor = p.UserID, status, a.Reason, a.ActorID
		since = a.CreatedAt
	}
	// One appeal per decision: a final answer on this removal or action
	// closes it. A new removal or action can be appealed again.
	decided, err := s.q.DecidedAppealSince(ctx, store.DecidedAppealSinceParams{AppellantID: p.UserID, TargetType: targetType, TargetID: arg.TargetID, Since: since})
	if err != nil {
		return Appeal{}, false, err
	}
	if decided {
		return Appeal{}, false, httpx.Unprocessable("already-appealed", "Already appealed", "This decision was already reviewed on appeal.")
	}
	rows, err := s.q.InsertAppeal(ctx, arg)
	if err != nil {
		return Appeal{}, false, err
	}
	if len(rows) == 0 {
		cur, err := s.q.OpenAppealFor(ctx, store.OpenAppealForParams{AppellantID: p.UserID, TargetType: targetType, TargetID: arg.TargetID})
		if err != nil {
			return Appeal{}, false, err
		}
		return toAppeal(cur), false, nil
	}
	return toAppeal(rows[0]), true, nil
}

func validAppealStatus(st string) bool {
	return st == AppealPending || st == AppealEscalated || st == AppealUpheld || st == AppealOverturned
}

func (s *service) AppealQueue(ctx context.Context, status string, mine bool, after *httpx.Cursor, limit int) (httpx.Page[Appeal], error) {
	p, err := s.authorizeModerator(ctx)
	if err != nil {
		return httpx.Page[Appeal]{}, err
	}
	var rows []store.ModerationAppeal
	if mine {
		arg := store.ListAppealsByReviewerParams{ReviewerID: uuid.NullUUID{UUID: p.UserID, Valid: true}, RowLimit: httpx.RowLimit(limit)}
		if after != nil {
			arg.AfterAt, arg.AfterID = &after.At, uuid.NullUUID{UUID: after.ID, Valid: true}
		}
		rows, err = s.q.ListAppealsByReviewer(ctx, arg)
	} else {
		if !validAppealStatus(status) {
			return httpx.Page[Appeal]{}, httpx.Validation("", httpx.FieldError{Field: "status", Message: "must be pending, escalated, upheld or overturned"})
		}
		arg := store.ListAppealsByStatusParams{Status: status, RowLimit: httpx.RowLimit(limit)}
		if after != nil {
			arg.AfterAt, arg.AfterID = &after.At, uuid.NullUUID{UUID: after.ID, Valid: true}
		}
		rows, err = s.q.ListAppealsByStatus(ctx, arg)
	}
	if err != nil {
		return httpx.Page[Appeal]{}, err
	}
	as := make([]Appeal, len(rows))
	for i, r := range rows {
		as[i] = toAppeal(r)
	}
	key := func(a Appeal) httpx.Cursor { return httpx.Cursor{At: a.CreatedAt, ID: a.ID} }
	if mine {
		key = func(a Appeal) httpx.Cursor { return httpx.Cursor{At: *a.DecidedAt, ID: a.ID} }
	}
	return httpx.BuildPage(as, limit, key), nil
}

func (s *service) GetAppeal(ctx context.Context, id uuid.UUID) (AppealContext, error) {
	if _, err := s.authorizeModerator(ctx); err != nil {
		return AppealContext{}, err
	}
	a, err := s.q.GetAppeal(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return AppealContext{}, httpx.NotFound("")
	}
	if err != nil {
		return AppealContext{}, err
	}
	out := AppealContext{Appeal: toAppeal(a)}
	n, err := s.q.CountAppealsByAppellant(ctx, a.AppellantID)
	if err != nil {
		return AppealContext{}, err
	}
	out.PreviousAppeals = n - 1
	now := time.Now()
	st, err := s.q.GetStanding(ctx, store.GetStandingParams{UserID: a.AppellantID, Now: now})
	switch {
	case err == nil:
		out.Standing = toStanding(st)
	case !errors.Is(err, pgx.ErrNoRows):
		return AppealContext{}, err
	}
	if out.Strikes, err = s.q.CountStrikesSince(ctx, store.CountStrikesSinceParams{UserID: a.AppellantID, Since: now.Add(-StrikeWindow)}); err != nil {
		return AppealContext{}, err
	}
	return out, nil
}

func (s *service) DecideAppeal(ctx context.Context, id uuid.UUID, outcome, note string) (Appeal, error) {
	p, err := s.authorizeModerator(ctx)
	if err != nil {
		return Appeal{}, err
	}
	note = clean(note)
	status := map[string]string{OutcomeOverturn: AppealOverturned, OutcomeUphold: AppealUpheld, OutcomeEscalate: AppealEscalated}[outcome]
	var fields []httpx.FieldError
	if status == "" {
		fields = append(fields, httpx.FieldError{Field: "outcome", Message: "must be overturn, uphold or escalate"})
	}
	if n := utf8.RuneCountInString(note); n < 1 || n > MaxNoteRunes {
		fields = append(fields, httpx.FieldError{Field: "note", Message: "must be 1 to 500 characters"})
	}
	if len(fields) > 0 {
		return Appeal{}, httpx.Validation("", fields...)
	}
	var out Appeal
	repeat := false
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		cur, err := q.GetAppealForUpdate(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("")
		}
		if err != nil {
			return err
		}
		if cur.Status == AppealUpheld || cur.Status == AppealOverturned || (cur.Status == AppealEscalated && status == AppealEscalated) {
			if cur.Status == status {
				out, repeat = toAppeal(cur), true // repeat of the same decision
				return nil
			}
			return httpx.Conflict("this appeal was already decided")
		}
		if cur.OriginalActor == p.UserID || cur.AppellantID == p.UserID {
			return httpx.Unprocessable("second-review", "Second review needed", "An appeal is decided by a moderator other than the one who took the action.")
		}
		a, err := q.DecideAppeal(ctx, store.DecideAppealParams{ID: id, Status: status, ReviewerID: uuid.NullUUID{UUID: p.UserID, Valid: true}, DecisionNote: note})
		if err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Entry{ActorID: p.UserID, Action: "appeal." + status, SubjectType: "appeal", SubjectID: id,
			Details: map[string]any{"target_type": a.TargetType, "target_id": a.TargetID.String(), "note": note}}); err != nil {
			return err
		}
		if status != AppealEscalated {
			ev := map[string]any{"appeal_id": id, "user_id": a.AppellantID, "status": status}
			if a.TargetType == AppealVideo {
				ev["video_id"] = a.TargetID
			}
			if _, err := events.Write(ctx, tx, events.Event{Subject: events.SubjectAppealDecided, Payload: ev}); err != nil {
				return err
			}
		}
		out = toAppeal(a)
		return nil
	})
	if err != nil || repeat || out.Status != AppealOverturned {
		return out, err
	}
	// Overturned: undo the action. Both steps are idempotent, so a failure
	// here is safe to retry by sending the same decision again.
	reason := "Appeal overturned"
	if out.TargetType == AppealVideo {
		if _, err := s.restore(ctx, p.UserID, out.TargetID, reason); err != nil {
			return Appeal{}, err
		}
		return out, nil
	}
	return out, s.reinstate(ctx, p.UserID, out.AppellantID, reason)
}

// reinstate clears an account's standing as actor (an overturned appeal).
func (s *service) reinstate(ctx context.Context, actor, userID uuid.UUID, reason string) error {
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if _, err := q.GetLatestStandingAction(ctx, userID); errors.Is(err, pgx.ErrNoRows) {
			return nil // already in good standing
		} else if err != nil {
			return err
		}
		if _, err := q.InsertAccountAction(ctx, store.InsertAccountActionParams{ID: uuid.New(), UserID: userID, Action: ActionReinstate, Reason: reason, ActorID: actor}); err != nil {
			return err
		}
		if err := q.DeleteStanding(ctx, userID); err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Entry{ActorID: actor, Action: "account.reinstate", SubjectType: "user", SubjectID: userID,
			Details: map[string]any{"action": ActionReinstate, "reason": reason}}); err != nil {
			return err
		}
		_, err := events.Write(ctx, tx, events.Event{Subject: events.SubjectAccountActioned, Payload: map[string]any{"user_id": userID, "action": ActionReinstate, "reason": reason}})
		return err
	})
	s.standing.forget(userID)
	return err
}

func (s *service) AppealStats(ctx context.Context, now time.Time) (AppealStats, error) {
	if _, err := s.authorizeModerator(ctx); err != nil {
		return AppealStats{}, err
	}
	r, err := s.q.AppealStats(ctx, now.Add(-30*24*time.Hour))
	if err != nil {
		return AppealStats{}, err
	}
	out := AppealStats{Pending: r.Pending, Escalated: r.Escalated, Decided30d: r.Decided30d, Overturned30d: r.Overturned30d}
	if r.Decided30d > 0 {
		d := time.Duration(r.MedianSeconds30d * float64(time.Second))
		out.MedianToDecision30d = &d
	}
	return out, nil
}
