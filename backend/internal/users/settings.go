package users

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/db"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
	"github.com/benjipro-bayou/loop-media/backend/internal/users/store"
)

// Account settings, screen time and family pairing (ADR 0042).

// Audience values for who may interact with a user.
const (
	Everyone  = "everyone"
	Followers = "followers"
	Friends   = "friends" // follow each other
	NoOne     = "no_one"
	OnlyMe    = "only_me"
)

// Privacy settings. Comments, mentions and direct messages are enforced by
// the server; duet, stitch and downloads by the apps.
type Privacy struct {
	PrivateAccount    bool   `json:"private_account"`
	SuggestAccount    bool   `json:"suggest_account"`
	Comments          string `json:"comments"`
	Mentions          string `json:"mentions"`
	Duet              string `json:"duet"`
	Stitch            string `json:"stitch"`
	Downloads         bool   `json:"downloads"`
	DirectMessages    string `json:"direct_messages"`
	LikedVideosPublic bool   `json:"liked_videos_public"`
}

// NotificationPrefs switch kinds of activity on and off.
type NotificationPrefs struct {
	Likes          bool   `json:"likes"`
	Comments       bool   `json:"comments"`
	NewFollowers   bool   `json:"new_followers"`
	Mentions       bool   `json:"mentions"`
	DirectMessages bool   `json:"direct_messages"`
	Live           bool   `json:"live"`
	QuietHours     string `json:"quiet_hours"` // off, 22-07, 23-08
	WeeklySummary  bool   `json:"weekly_summary"`
}

// ContentPrefs shape the For You feed.
type ContentPrefs struct {
	RestrictedMode bool           `json:"restricted_mode"`
	Keywords       []string       `json:"keywords"`
	Topics         map[string]int `json:"topics"` // 1 less, 2 default, 3 more
	// Languages the viewer wants in For You (ADR 0056); empty = defaults
	// for their country.
	Languages []string `json:"languages"`
}

// Languages a viewer can pick for the For You feed.
var Languages = []string{"am", "en", "om", "ti", "so"}

// Wellbeing holds screen-time limits and reminders.
type Wellbeing struct {
	DailyLimitMinutes int  `json:"daily_limit_minutes"` // 0 = off
	SleepReminder     bool `json:"sleep_reminder"`
	BreakReminder     bool `json:"break_reminder"`
}

// Settings is a user's whole settings document.
type Settings struct {
	Privacy       Privacy           `json:"privacy"`
	Notifications NotificationPrefs `json:"notifications"`
	Content       ContentPrefs      `json:"content"`
	Interests     []string          `json:"interests"`
	Wellbeing     Wellbeing         `json:"wellbeing"`
}

// Controls are what a paired parent sets for a teen; they override the
// teen's own settings.
type Controls struct {
	DailyLimitMinutes int  `json:"daily_limit_minutes"` // 0 = the teen's own
	RestrictedMode    bool `json:"restricted_mode"`
	DirectMessagesOff bool `json:"direct_messages_off"`
	SearchLimited     bool `json:"search_limited"` // no people or LIVE search
}

// Limits on settings values.
const (
	MaxKeywords      = 200
	MaxKeywordRunes  = 40
	MaxInterests     = 30
	MaxTopics        = 30
	MaxTeensPerAdult = 5
	InviteTTL        = 15 * time.Minute
	// ScreenTimeKeep is how long daily screen time is kept.
	ScreenTimeKeep = 90 * 24 * time.Hour
)

// DailyLimits are the daily screen-time limits a user can pick (0 = off).
var DailyLimits = []int{0, 30, 45, 60, 90, 120}

// DefaultSettings is what a user has before changing anything.
func DefaultSettings() Settings {
	return Settings{
		Privacy: Privacy{SuggestAccount: true, Comments: Everyone, Mentions: Everyone, Duet: Everyone, Stitch: Everyone,
			Downloads: true, DirectMessages: Everyone},
		Notifications: NotificationPrefs{Likes: true, Comments: true, NewFollowers: true, Mentions: true, DirectMessages: true,
			Live: true, QuietHours: "off", WeeklySummary: true},
		Content:   ContentPrefs{Keywords: []string{}, Topics: map[string]int{}, Languages: []string{}},
		Interests: []string{},
	}
}

func oneOf(field, v string, allowed ...string) error {
	if !slices.Contains(allowed, v) {
		return httpx.Validation("", httpx.FieldError{Field: field, Message: "must be one of " + strings.Join(allowed, ", ")})
	}
	return nil
}

// Clean validates s and normalises keywords and interests.
func (s Settings) Clean() (Settings, error) {
	p := s.Privacy
	for _, c := range []struct{ f, v string }{{"privacy.comments", p.Comments}, {"privacy.duet", p.Duet}, {"privacy.stitch", p.Stitch}} {
		if err := oneOf(c.f, c.v, Everyone, Followers, Friends, NoOne, OnlyMe); err != nil {
			return s, err
		}
	}
	if err := oneOf("privacy.mentions", p.Mentions, Everyone, Friends, NoOne); err != nil {
		return s, err
	}
	if err := oneOf("privacy.direct_messages", p.DirectMessages, Everyone, Friends, NoOne); err != nil {
		return s, err
	}
	if err := oneOf("notifications.quiet_hours", s.Notifications.QuietHours, "off", "22-07", "23-08"); err != nil {
		return s, err
	}
	if !slices.Contains(DailyLimits, s.Wellbeing.DailyLimitMinutes) {
		return s, httpx.Validation("", httpx.FieldError{Field: "wellbeing.daily_limit_minutes", Message: "must be 0, 30, 45, 60, 90 or 120"})
	}
	clean := func(field string, in []string, maxN int) ([]string, error) {
		out := []string{}
		for _, w := range in {
			w = strings.ToLower(strings.TrimSpace(w))
			if w == "" || slices.Contains(out, w) {
				continue
			}
			if utf8.RuneCountInString(w) > MaxKeywordRunes {
				return nil, httpx.Validation("", httpx.FieldError{Field: field, Message: "entries must be at most 40 characters"})
			}
			out = append(out, w)
		}
		if len(out) > maxN {
			return nil, httpx.Validation("", httpx.FieldError{Field: field, Message: "has too many entries"})
		}
		return out, nil
	}
	var err error
	if s.Content.Keywords, err = clean("content.keywords", s.Content.Keywords, MaxKeywords); err != nil {
		return s, err
	}
	if s.Interests, err = clean("interests", s.Interests, MaxInterests); err != nil {
		return s, err
	}
	langs := []string{}
	for _, l := range s.Content.Languages {
		if !slices.Contains(Languages, l) {
			return s, httpx.Validation("", httpx.FieldError{Field: "content.languages", Message: "must be am, en, om, ti or so"})
		}
		if !slices.Contains(langs, l) {
			langs = append(langs, l)
		}
	}
	s.Content.Languages = langs
	if s.Content.Topics == nil {
		s.Content.Topics = map[string]int{}
	}
	if len(s.Content.Topics) > MaxTopics {
		return s, httpx.Validation("", httpx.FieldError{Field: "content.topics", Message: "has too many topics"})
	}
	for k, v := range s.Content.Topics {
		if v < 1 || v > 3 || k == "" || utf8.RuneCountInString(k) > MaxKeywordRunes {
			return s, httpx.Validation("", httpx.FieldError{Field: "content.topics", Message: "levels are 1 (less), 2 or 3 (more)"})
		}
	}
	return s, nil
}

// Apply returns s with a parent's controls on top.
func (c Controls) Apply(s Settings) Settings {
	if c.DailyLimitMinutes > 0 {
		s.Wellbeing.DailyLimitMinutes = c.DailyLimitMinutes
	}
	if c.RestrictedMode {
		s.Content.RestrictedMode = true
	}
	if c.DirectMessagesOff {
		s.Privacy.DirectMessages = NoOne
	}
	return s
}

// Clean validates the controls.
func (c Controls) Clean() (Controls, error) {
	if !slices.Contains(DailyLimits, c.DailyLimitMinutes) {
		return c, httpx.Validation("", httpx.FieldError{Field: "daily_limit_minutes", Message: "must be 0, 30, 45, 60, 90 or 120"})
	}
	return c, nil
}

// Account is a user's own settings with any parent controls.
type Account struct {
	Settings Settings
	// Effective is Settings with Controls applied: what the server enforces.
	Effective Settings
	// ManagedBy is the paired parent, if any.
	ManagedBy *uuid.UUID
	Controls  *Controls
}

// FamilyLink pairs a parent with a teen.
type FamilyLink struct {
	ParentID  uuid.UUID
	TeenID    uuid.UUID
	Controls  Controls
	CreatedAt time.Time
}

// Day is one day of screen time.
type Day struct {
	Day     time.Time
	Seconds int32
}

// ScreenTime is the last 14 days of use.
type ScreenTime struct {
	Days []Day
	// Averages are per day over the last 7 days and the 7 before, counting
	// days with no use as zero.
	ThisWeekAverage int32
	LastWeekAverage int32
	DailyLimit      int
}

// SettingsService is the settings, screen-time and family part of Service.
type SettingsService interface {
	// Settings returns the caller's settings and any parent controls.
	Settings(ctx context.Context) (Account, error)
	// PutSettings replaces the caller's settings.
	PutSettings(ctx context.Context, s Settings) (Account, error)
	// RecordScreenTime stores the caller's running total for a UTC day
	// (yesterday, today or tomorrow, for clocks across midnight).
	RecordScreenTime(ctx context.Context, day time.Time, seconds int32) error
	// ScreenTime is the caller's last 14 days.
	ScreenTime(ctx context.Context) (ScreenTime, error)
	// FamilyInvite makes a one-time pairing code for the caller as parent.
	FamilyInvite(ctx context.Context) (code string, expires time.Time, err error)
	// JoinFamily redeems a code: the caller becomes the code owner's teen.
	JoinFamily(ctx context.Context, code string) (FamilyLink, error)
	// Family lists the caller's teens and their own parent link, if any.
	Family(ctx context.Context) (teens []FamilyLink, parent *FamilyLink, err error)
	// SetControls changes a teen's controls (their parent only).
	SetControls(ctx context.Context, teen uuid.UUID, c Controls) (FamilyLink, error)
	// Unpair removes a link; the parent or the teen may do it.
	Unpair(ctx context.Context, teen uuid.UUID) error
	// TeenScreenTime is a teen's screen time, for their parent.
	TeenScreenTime(ctx context.Context, teen uuid.UUID) (ScreenTime, error)
	// Private says whether a user's account is private (shown on their
	// profile, so no caller check).
	Private(ctx context.Context, id uuid.UUID) (bool, error)
	// PrivateAmong returns those of ids whose account is private.
	PrivateAmong(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error)
	// ClosedAmong returns those of ids whose account is closed (ADR 0066).
	ClosedAmong(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error)
	// SettingsOf returns any user's effective settings, for privacy checks
	// on what others may see. No caller check.
	SettingsOf(ctx context.Context, id uuid.UUID) (Settings, error)
}

// EffectiveSettings returns a user's settings with parent controls
// applied, for other modules enforcing them. No caller check.
func EffectiveSettings(ctx context.Context, pool *pgxpool.Pool, id uuid.UUID) (Settings, error) {
	a, err := account(ctx, store.New(pool), id)
	return a.Effective, err
}

// SettingsFunc reads a user's effective settings; other modules take one
// so they can be tested without the users schema.
type SettingsFunc func(ctx context.Context, id uuid.UUID) (Settings, error)

// SettingsReader returns a SettingsFunc over pool.
func SettingsReader(pool *pgxpool.Pool) SettingsFunc {
	return func(ctx context.Context, id uuid.UUID) (Settings, error) { return EffectiveSettings(ctx, pool, id) }
}

func account(ctx context.Context, q *store.Queries, id uuid.UUID) (Account, error) {
	s := DefaultSettings()
	doc, err := q.GetSettings(ctx, id)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return Account{}, err
	default:
		// Stored over the defaults: keys added later keep their default.
		if err := json.Unmarshal(doc, &s); err != nil {
			return Account{}, err
		}
	}
	a := Account{Settings: s, Effective: s}
	link, err := q.GetFamilyLink(ctx, id)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return Account{}, err
	default:
		var c Controls
		_ = json.Unmarshal(link.Controls, &c)
		a.ManagedBy, a.Controls = &link.ParentID, &c
		a.Effective = c.Apply(s)
	}
	return a, nil
}

func (s *service) Settings(ctx context.Context) (Account, error) {
	u, err := s.Me(ctx)
	if err != nil {
		return Account{}, err
	}
	return account(ctx, s.q, u.ID)
}

func (s *service) PutSettings(ctx context.Context, in Settings) (Account, error) {
	u, err := s.Me(ctx)
	if err != nil {
		return Account{}, err
	}
	in, err = in.Clean()
	if err != nil {
		return Account{}, err
	}
	doc, err := json.Marshal(in)
	if err != nil {
		return Account{}, err
	}
	if err := s.q.PutSettings(ctx, store.PutSettingsParams{UserID: u.ID, Doc: doc}); err != nil {
		return Account{}, err
	}
	return account(ctx, s.q, u.ID)
}

func utcDay(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func (s *service) RecordScreenTime(ctx context.Context, day time.Time, seconds int32) error {
	u, err := s.Me(ctx)
	if err != nil {
		return err
	}
	today := utcDay(time.Now())
	day = utcDay(day)
	if day.Before(today.AddDate(0, 0, -1)) || day.After(today.AddDate(0, 0, 1)) {
		return httpx.Unprocessable("day-out-of-range", "Day out of range", "screen time is reported for yesterday, today or tomorrow (UTC) only")
	}
	if seconds < 0 || seconds > 86400 {
		return httpx.Validation("", httpx.FieldError{Field: "seconds", Message: "must be 0 to 86400"})
	}
	return s.q.RecordScreenTime(ctx, store.RecordScreenTimeParams{UserID: u.ID, Day: pgtype.Date{Time: day, Valid: true}, Seconds: seconds})
}

func screenTime(ctx context.Context, q *store.Queries, id uuid.UUID) (ScreenTime, error) {
	today := utcDay(time.Now())
	since := today.AddDate(0, 0, -13)
	rows, err := q.ScreenTimeSince(ctx, store.ScreenTimeSinceParams{UserID: id, Since: pgtype.Date{Time: since, Valid: true}})
	if err != nil {
		return ScreenTime{}, err
	}
	byDay := map[time.Time]int32{}
	for _, r := range rows {
		byDay[utcDay(r.Day.Time)] = r.Seconds
	}
	out := ScreenTime{Days: make([]Day, 0, 14)}
	var this, last int64
	for i := 13; i >= 0; i-- {
		d := today.AddDate(0, 0, -i)
		sec := byDay[d]
		out.Days = append(out.Days, Day{Day: d, Seconds: sec})
		if i < 7 {
			this += int64(sec)
		} else {
			last += int64(sec)
		}
	}
	out.ThisWeekAverage, out.LastWeekAverage = int32(this/7), int32(last/7) // #nosec G115 -- at most 86400
	a, err := account(ctx, q, id)
	if err != nil {
		return ScreenTime{}, err
	}
	out.DailyLimit = a.Effective.Wellbeing.DailyLimitMinutes
	return out, nil
}

func (s *service) ScreenTime(ctx context.Context) (ScreenTime, error) {
	u, err := s.Me(ctx)
	if err != nil {
		return ScreenTime{}, err
	}
	return screenTime(ctx, s.q, u.ID)
}

// PurgeScreenTime deletes daily screen time past ScreenTimeKeep (hourly job).
func PurgeScreenTime(ctx context.Context, pool *pgxpool.Pool, now time.Time) (int64, error) {
	return store.New(pool).PurgeScreenTimeBefore(ctx, pgtype.Date{Time: utcDay(now.Add(-ScreenTimeKeep)), Valid: true})
}

// codeAlphabet leaves out 0/O and 1/I/L, which are easy to misread.
const codeAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"

func hashCode(code string) string {
	sum := sha256.Sum256([]byte(strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(code), "-", ""))))
	return hex.EncodeToString(sum[:])
}

func (s *service) FamilyInvite(ctx context.Context) (string, time.Time, error) {
	u, err := s.Me(ctx)
	if err != nil {
		return "", time.Time{}, err
	}
	if _, err := s.q.GetFamilyLink(ctx, u.ID); err == nil {
		return "", time.Time{}, httpx.Unprocessable("family-teen", "Managed account", "an account managed by a parent cannot add family members")
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return "", time.Time{}, err
	}
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", time.Time{}, err
	}
	code := make([]byte, 8)
	for i, x := range b {
		code[i] = codeAlphabet[int(x)%len(codeAlphabet)]
	}
	exp := time.Now().Add(InviteTTL).UTC()
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		// One live code per parent; expired codes are cleared too.
		if err := q.DeleteParentInvites(ctx, u.ID); err != nil {
			return err
		}
		return q.InsertFamilyInvite(ctx, store.InsertFamilyInviteParams{CodeHash: hashCode(string(code)), ParentID: u.ID, ExpiresAt: exp})
	})
	if err != nil {
		return "", time.Time{}, err
	}
	return string(code[:4]) + "-" + string(code[4:]), exp, nil
}

func linkOut(l store.UsersFamilyLink) FamilyLink {
	var c Controls
	_ = json.Unmarshal(l.Controls, &c)
	return FamilyLink{ParentID: l.ParentID, TeenID: l.TeenID, Controls: c, CreatedAt: l.CreatedAt}
}

func (s *service) JoinFamily(ctx context.Context, code string) (FamilyLink, error) {
	u, err := s.Me(ctx)
	if err != nil {
		return FamilyLink{}, err
	}
	var out FamilyLink
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		parent, err := q.TakeFamilyInvite(ctx, hashCode(code))
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.Unprocessable("family-code-invalid", "Code not valid", "the code is wrong or has expired; ask for a new one")
		}
		if err != nil {
			return err
		}
		if parent == u.ID {
			return httpx.Unprocessable("family-code-invalid", "Code not valid", "you cannot pair with yourself")
		}
		// Serialise links per parent so the teen limit holds.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 42))", parent.String()); err != nil {
			return err
		}
		isParent, err := q.IsFamilyParent(ctx, u.ID)
		if err != nil {
			return err
		}
		if isParent {
			return httpx.Unprocessable("family-parent", "Already a parent", "an account that manages others cannot be managed")
		}
		if _, err := q.GetFamilyLink(ctx, u.ID); err == nil {
			return httpx.Unprocessable("family-linked", "Already paired", "this account is already paired with a parent")
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if _, err := q.GetFamilyLink(ctx, parent); err == nil {
			return httpx.Unprocessable("family-teen", "Managed account", "the code's owner is managed by a parent")
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		n, err := q.CountFamilyTeens(ctx, parent)
		if err != nil {
			return err
		}
		if n >= MaxTeensPerAdult {
			return httpx.Unprocessable("family-full", "Family full", "a parent can manage up to 5 accounts")
		}
		l, err := q.InsertFamilyLink(ctx, store.InsertFamilyLinkParams{TeenID: u.ID, ParentID: parent})
		out = linkOut(l)
		return err
	})
	return out, err
}

func (s *service) Family(ctx context.Context) ([]FamilyLink, *FamilyLink, error) {
	u, err := s.Me(ctx)
	if err != nil {
		return nil, nil, err
	}
	rows, err := s.q.ListFamilyTeens(ctx, u.ID)
	if err != nil {
		return nil, nil, err
	}
	teens := make([]FamilyLink, len(rows))
	for i, r := range rows {
		teens[i] = linkOut(r)
	}
	var parent *FamilyLink
	if l, err := s.q.GetFamilyLink(ctx, u.ID); err == nil {
		p := linkOut(l)
		parent = &p
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, err
	}
	return teens, parent, nil
}

// ownTeen returns the caller's link to teen, or 404.
func (s *service) ownTeen(ctx context.Context, teen uuid.UUID) (store.UsersFamilyLink, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return store.UsersFamilyLink{}, err
	}
	l, err := s.q.GetFamilyLink(ctx, teen)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && l.ParentID != p.UserID) {
		return l, httpx.NotFound("")
	}
	return l, err
}

func (s *service) SetControls(ctx context.Context, teen uuid.UUID, c Controls) (FamilyLink, error) {
	l, err := s.ownTeen(ctx, teen)
	if err != nil {
		return FamilyLink{}, err
	}
	if c, err = c.Clean(); err != nil {
		return FamilyLink{}, err
	}
	doc, err := json.Marshal(c)
	if err != nil {
		return FamilyLink{}, err
	}
	r, err := s.q.SetFamilyControls(ctx, store.SetFamilyControlsParams{TeenID: teen, ParentID: l.ParentID, Controls: doc})
	if err != nil {
		return FamilyLink{}, err
	}
	return linkOut(r), nil
}

func (s *service) Unpair(ctx context.Context, teen uuid.UUID) error {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return err
	}
	n, err := s.q.DeleteFamilyLink(ctx, store.DeleteFamilyLinkParams{TeenID: teen, Caller: p.UserID})
	if err != nil {
		return err
	}
	if n == 0 {
		return httpx.NotFound("")
	}
	return nil
}

func (s *service) TeenScreenTime(ctx context.Context, teen uuid.UUID) (ScreenTime, error) {
	if _, err := s.ownTeen(ctx, teen); err != nil {
		return ScreenTime{}, err
	}
	return screenTime(ctx, s.q, teen)
}

// FollowsFunc says whether follower follows followee (social.Service).
type FollowsFunc func(ctx context.Context, follower, followee uuid.UUID) (bool, error)

// Reaches says whether actor may reach owner under an audience setting:
// everyone; followers (actor follows owner); friends (they follow each
// other); no_one and only_me (nobody else). The owner always may.
func Reaches(ctx context.Context, audience string, owner, actor uuid.UUID, follows FollowsFunc) (bool, error) {
	if owner == actor {
		return true, nil
	}
	switch audience {
	case Everyone, "":
		return true, nil
	case Followers, Friends:
		if follows == nil {
			return false, nil
		}
		f, err := follows(ctx, actor, owner)
		if err != nil || !f || audience == Followers {
			return f, err
		}
		return follows(ctx, owner, actor)
	}
	return false, nil
}

// IDsByHandles maps handles to user IDs; unknown handles are left out. No
// caller check: it is for background consumers such as @mentions.
func IDsByHandles(ctx context.Context, pool *pgxpool.Pool, handles []string) (map[string]uuid.UUID, error) {
	rows, err := store.New(pool).UsersByHandles(ctx, handles)
	if err != nil {
		return nil, err
	}
	out := make(map[string]uuid.UUID, len(rows))
	for _, r := range rows {
		out[r.Handle] = r.ID
	}
	return out, nil
}

func (s *service) Private(ctx context.Context, id uuid.UUID) (bool, error) {
	a, err := account(ctx, s.q, id)
	return a.Effective.Privacy.PrivateAccount, err
}

func (s *service) PrivateAmong(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error) {
	return s.q.PrivateAmong(ctx, ids)
}

func (s *service) SettingsOf(ctx context.Context, id uuid.UUID) (Settings, error) {
	a, err := account(ctx, s.q, id)
	return a.Effective, err
}
