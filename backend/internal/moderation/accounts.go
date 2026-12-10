package moderation

import (
	"context"
	"errors"
	"sync"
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

// Account enforcement (ADR 0022). A moderator restricts (no posting),
// suspends (no use except reading the account and contacting support, for
// a number of days or until reinstated), bans, reinstates, or gives a
// strike. Every action is audited; the standing in force is enforced for
// each request by authz.StandingMiddleware.

// Account actions.
const (
	ActionRestrict  = "restrict"
	ActionSuspend   = "suspend"
	ActionBan       = "ban"
	ActionReinstate = "reinstate"
	ActionStrike    = "strike"
)

// StrikeWindow is how long a strike counts (OQ-U2 until policy confirms it).
const StrikeWindow = 90 * 24 * time.Hour

// MaxActionDays bounds a timed restriction or suspension.
const MaxActionDays = 365

// AccountAction is one action a moderator took on an account.
type AccountAction struct {
	ID        uuid.UUID
	Action    string
	Reason    string
	Note      string
	Until     *time.Time
	ActorID   uuid.UUID
	CreatedAt time.Time
}

// Account is an account's enforcement record.
type Account struct {
	UserID uuid.UUID
	// Standing in force; the zero value is good standing.
	Standing authz.Standing
	// Strikes within StrikeWindow.
	Strikes int64
	// ReportsTotal and ReportsOpen count reports on the account itself.
	ReportsTotal, ReportsOpen int64
	// Actions is the newest 50 actions.
	Actions []AccountAction
}

// NewAccountAction is the input to Act.
type NewAccountAction struct {
	Action string
	Reason string
	Note   string
	// Days, for restrict and suspend, ends the action on its own; 0 means
	// until a moderator reinstates the account.
	Days int
}

// StandingEntry is an account in one standing, for the directory filters.
type StandingEntry struct {
	UserID    uuid.UUID
	Standing  authz.Standing
	UpdatedAt time.Time
}

func (s *service) Account(ctx context.Context, userID uuid.UUID) (Account, error) {
	if _, err := s.authorizeModerator(ctx); err != nil {
		return Account{}, err
	}
	return s.account(ctx, s.q, userID, time.Now())
}

func (s *service) account(ctx context.Context, q *store.Queries, userID uuid.UUID, now time.Time) (Account, error) {
	out := Account{UserID: userID}
	st, err := q.GetStanding(ctx, store.GetStandingParams{UserID: userID, Now: now})
	switch {
	case err == nil:
		out.Standing = toStanding(st)
	case !errors.Is(err, pgx.ErrNoRows):
		return Account{}, err
	}
	if out.Strikes, err = q.CountStrikesSince(ctx, store.CountStrikesSinceParams{UserID: userID, Since: now.Add(-StrikeWindow)}); err != nil {
		return Account{}, err
	}
	rc, err := q.CountReportsOnTarget(ctx, userID)
	if err != nil {
		return Account{}, err
	}
	out.ReportsTotal, out.ReportsOpen = rc.Total, rc.Open
	rows, err := q.ListAccountActions(ctx, store.ListAccountActionsParams{UserID: userID, RowLimit: 50})
	if err != nil {
		return Account{}, err
	}
	for _, r := range rows {
		out.Actions = append(out.Actions, AccountAction{ID: r.ID, Action: r.Action, Reason: r.Reason, Note: r.Note, Until: r.Until, ActorID: r.ActorID, CreatedAt: r.CreatedAt})
	}
	return out, nil
}

func toStanding(r store.ModerationAccountStanding) authz.Standing {
	return authz.Standing{Status: r.Status, Reason: r.Reason, Until: r.Until}
}

func (s *service) Act(ctx context.Context, userID uuid.UUID, in NewAccountAction) (Account, error) {
	p, err := s.authorizeModerator(ctx)
	if err != nil {
		return Account{}, err
	}
	in.Reason, in.Note = clean(in.Reason), clean(in.Note)
	var fields []httpx.FieldError
	switch in.Action {
	case ActionRestrict, ActionSuspend:
		if in.Days < 0 || in.Days > MaxActionDays {
			fields = append(fields, httpx.FieldError{Field: "days", Message: "must be 0 (until reinstated) to 365"})
		}
	case ActionBan, ActionReinstate, ActionStrike:
		if in.Days != 0 {
			fields = append(fields, httpx.FieldError{Field: "days", Message: "only applies to restrict and suspend"})
		}
	default:
		fields = append(fields, httpx.FieldError{Field: "action", Message: "must be restrict, suspend, ban, reinstate or strike"})
	}
	if n := utf8.RuneCountInString(in.Reason); n < 1 || n > MaxReasonRunes {
		fields = append(fields, httpx.FieldError{Field: "reason", Message: "must be 1 to 80 characters"})
	}
	if utf8.RuneCountInString(in.Note) > MaxNoteRunes {
		fields = append(fields, httpx.FieldError{Field: "note", Message: "must be at most 500 characters"})
	}
	if len(fields) > 0 {
		return Account{}, httpx.Validation("", fields...)
	}
	if userID == p.UserID {
		return Account{}, httpx.Unprocessable("own-account", "Not allowed on your own account", "Ask another moderator to act on your account.")
	}
	if _, err := s.users.Get(ctx, userID); err != nil {
		return Account{}, err
	}
	now := time.Now()
	var until *time.Time
	if in.Days > 0 {
		t := now.Add(time.Duration(in.Days) * 24 * time.Hour)
		until = &t
	}
	var out Account
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		a, err := q.InsertAccountAction(ctx, store.InsertAccountActionParams{ID: uuid.New(), UserID: userID, Action: in.Action,
			Reason: in.Reason, Note: in.Note, Until: until, ActorID: p.UserID})
		if err != nil {
			return err
		}
		switch in.Action {
		case ActionRestrict, ActionSuspend, ActionBan:
			status := map[string]string{ActionRestrict: authz.StandingRestricted, ActionSuspend: authz.StandingSuspended, ActionBan: authz.StandingBanned}[in.Action]
			err = q.UpsertStanding(ctx, store.UpsertStandingParams{UserID: userID, Status: status, Reason: in.Reason, Until: until, ActionID: a.ID})
		case ActionReinstate:
			err = q.DeleteStanding(ctx, userID)
		}
		if err != nil {
			return err
		}
		details := map[string]any{"action": in.Action, "reason": in.Reason, "note": in.Note}
		if until != nil {
			details["until"] = until.UTC()
		}
		if err := audit.Record(ctx, tx, audit.Entry{ActorID: p.UserID, Action: "account." + in.Action, SubjectType: "user", SubjectID: userID, Details: details}); err != nil {
			return err
		}
		ev := map[string]any{"user_id": userID, "action": in.Action, "reason": in.Reason}
		if _, err := events.Write(ctx, tx, events.Event{Subject: events.SubjectAccountActioned, Payload: ev}); err != nil {
			return err
		}
		out, err = s.account(ctx, q, userID, now)
		return err
	})
	if err != nil {
		return Account{}, err
	}
	s.standing.forget(userID)
	return out, nil
}

func (s *service) Accounts(ctx context.Context, status string, after *httpx.Cursor, limit int) (httpx.Page[StandingEntry], error) {
	if _, err := s.authorizeModerator(ctx); err != nil {
		return httpx.Page[StandingEntry]{}, err
	}
	if status != authz.StandingRestricted && status != authz.StandingSuspended && status != authz.StandingBanned {
		return httpx.Page[StandingEntry]{}, httpx.Validation("", httpx.FieldError{Field: "status", Message: "must be restricted, suspended or banned"})
	}
	arg := store.ListStandingByStatusParams{Status: status, Now: time.Now(), RowLimit: httpx.RowLimit(limit)}
	if after != nil {
		arg.AfterAt = &after.At
		arg.AfterID = uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.q.ListStandingByStatus(ctx, arg)
	if err != nil {
		return httpx.Page[StandingEntry]{}, err
	}
	es := make([]StandingEntry, len(rows))
	for i, r := range rows {
		es[i] = StandingEntry{UserID: r.UserID, Standing: toStanding(r), UpdatedAt: r.UpdatedAt}
	}
	return httpx.BuildPage(es, limit, func(e StandingEntry) httpx.Cursor { return httpx.Cursor{At: e.UpdatedAt, ID: e.UserID} }), nil
}

func (s *service) StandingCounts(ctx context.Context) (map[string]int64, error) {
	if _, err := s.authorizeModerator(ctx); err != nil {
		return nil, err
	}
	rows, err := s.q.CountStandingByStatus(ctx, time.Now())
	if err != nil {
		return nil, err
	}
	out := map[string]int64{authz.StandingRestricted: 0, authz.StandingSuspended: 0, authz.StandingBanned: 0}
	for _, r := range rows {
		out[r.Status] = r.N
	}
	return out, nil
}

func (s *service) Standings(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]authz.Standing, error) {
	if _, err := s.authorizeModerator(ctx); err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]authz.Standing, len(ids))
	now := time.Now()
	for _, id := range ids {
		st, err := s.q.GetStanding(ctx, store.GetStandingParams{UserID: id, Now: now})
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out[id] = toStanding(st)
	}
	return out, nil
}

func (s *service) ReportCounts(ctx context.Context, targets []uuid.UUID) (map[uuid.UUID]int64, error) {
	if _, err := s.authorizeModerator(ctx); err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]int64, len(targets))
	if len(targets) == 0 {
		return out, nil
	}
	rows, err := s.q.CountReportsOnTargets(ctx, targets)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.TargetID] = r.N
	}
	return out, nil
}

// TakeDown removes a video from the content list (not from a report).
func (s *service) TakeDown(ctx context.Context, videoID uuid.UUID, reason string) (content.Video, error) {
	p, reason, err := s.videoActionCheck(ctx, reason)
	if err != nil {
		return content.Video{}, err
	}
	v, err := s.videos.Remove(ctx, videoID)
	if err != nil {
		return content.Video{}, err
	}
	// The content change and the moderation and audit rows are separate
	// transactions (the modules own their schemas); a failure here is
	// reported so the moderator retries, and both steps are idempotent.
	return v, db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := s.recordRemoval(ctx, tx, p.UserID, v, reason); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: p.UserID, Action: "video.removed", SubjectType: "video", SubjectID: videoID,
			Details: map[string]any{"reason": reason, "creator_id": v.CreatorID.String()}})
	})
}

// Restore puts a removed video back.
func (s *service) Restore(ctx context.Context, videoID uuid.UUID, reason string) (content.Video, error) {
	p, reason, err := s.videoActionCheck(ctx, reason)
	if err != nil {
		return content.Video{}, err
	}
	v, err := s.restore(ctx, p.UserID, videoID, reason)
	return v, err
}

func (s *service) restore(ctx context.Context, actor, videoID uuid.UUID, reason string) (content.Video, error) {
	v, err := s.videos.Restore(ctx, videoID)
	if err != nil {
		return content.Video{}, err
	}
	return v, db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := s.q.WithTx(tx).DeleteVideoRemoval(ctx, videoID); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor, Action: "video.restored", SubjectType: "video", SubjectID: videoID,
			Details: map[string]any{"reason": reason, "creator_id": v.CreatorID.String()}})
	})
}

func (s *service) videoActionCheck(ctx context.Context, reason string) (authz.Principal, string, error) {
	p, err := s.authorizeModerator(ctx)
	if err != nil {
		return p, "", err
	}
	reason = clean(reason)
	if n := utf8.RuneCountInString(reason); n < 1 || n > MaxReasonRunes {
		return p, "", httpx.Validation("", httpx.FieldError{Field: "reason", Message: "must be 1 to 80 characters"})
	}
	return p, reason, nil
}

// recordRemoval keeps why a video was taken down (for the creator and an
// appeal) and tells the creator, once per removal.
func (s *service) recordRemoval(ctx context.Context, tx pgx.Tx, actor uuid.UUID, v content.Video, reason string) error {
	q := s.q.WithTx(tx)
	if _, err := q.GetVideoRemoval(ctx, v.ID); err == nil {
		return nil // already recorded
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if err := q.UpsertVideoRemoval(ctx, store.UpsertVideoRemovalParams{VideoID: v.ID, CreatorID: v.CreatorID, Reason: reason, ActorID: actor}); err != nil {
		return err
	}
	_, err := events.Write(ctx, tx, events.Event{Subject: events.SubjectContentRemoved, Payload: map[string]any{
		"video_id": v.ID, "creator_id": v.CreatorID, "reason": reason,
	}})
	return err
}

// StandingCache answers authz.StandingMiddleware's lookups from the
// database, keeping each answer for a short time. Act forgets the cached
// answer on this instance; other instances see a change within TTL.
type StandingCache struct {
	q   *store.Queries
	ttl time.Duration
	mu  sync.Mutex
	m   map[uuid.UUID]cachedStanding
}

type cachedStanding struct {
	st  authz.Standing
	exp time.Time
}

// StandingTTL is how long a looked-up standing is reused.
const StandingTTL = 15 * time.Second

// NewStandingCache returns a cache over pool.
func NewStandingCache(pool *pgxpool.Pool, ttl time.Duration) *StandingCache {
	return &StandingCache{q: store.New(pool), ttl: ttl, m: map[uuid.UUID]cachedStanding{}}
}

// Lookup implements authz.StandingLookup.
func (c *StandingCache) Lookup(ctx context.Context, userID uuid.UUID) (authz.Standing, error) {
	now := time.Now()
	c.mu.Lock()
	if e, ok := c.m[userID]; ok && now.Before(e.exp) {
		c.mu.Unlock()
		return e.st, nil
	}
	c.mu.Unlock()
	var st authz.Standing
	r, err := c.q.GetStanding(ctx, store.GetStandingParams{UserID: userID, Now: now})
	switch {
	case err == nil:
		st = toStanding(r)
	case !errors.Is(err, pgx.ErrNoRows):
		return authz.Standing{}, err
	}
	exp := now.Add(c.ttl)
	if st.Until != nil && st.Until.Before(exp) {
		exp = *st.Until
	}
	c.mu.Lock()
	if len(c.m) > 100_000 {
		c.m = map[uuid.UUID]cachedStanding{} // bound memory; entries are cheap to refetch
	}
	c.m[userID] = cachedStanding{st: st, exp: exp}
	c.mu.Unlock()
	return st, nil
}

func (c *StandingCache) forget(userID uuid.UUID) {
	if c == nil {
		return
	}
	c.mu.Lock()
	delete(c.m, userID)
	c.mu.Unlock()
}
