// Package live owns LIVE streams (ADR 0020): a creator creates a stream and
// gets a one-time stream key for an encoder; the media server
// (OvenMediaEngine) asks Admit whether a key may publish, which takes the
// stream live; viewers watch LL-HLS, send heartbeats and chat; moderators
// can stop a stream. Authorization is checked here.
package live

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/audit"
	"github.com/benjipro-bayou/loop-media/backend/internal/live/store"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/db"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
	"github.com/benjipro-bayou/loop-media/backend/internal/users"
)

// Stream statuses.
const (
	StatusCreated = "created" // waiting for the encoder
	StatusLive    = "live"
	StatusEnded   = "ended"   // by the creator or the encoder disconnecting
	StatusStopped = "stopped" // by a moderator
)

const (
	// ViewerWindow: a viewer counts while their last heartbeat is this recent.
	ViewerWindow = 30 * time.Second
	// Chat limits: at most ChatBurst messages per ChatWindow per viewer.
	ChatBurst  = 5
	ChatWindow = 10 * time.Second
	keyPrefix  = "lk_"
)

// Stream is a LIVE stream as clients see it.
type Stream struct {
	ID          uuid.UUID
	CreatorID   uuid.UUID
	Title       string
	Topic       string
	Status      string
	CreatedAt   time.Time
	StartedAt   *time.Time
	EndedAt     *time.Time
	StopReason  string
	Viewers     int64
	PeakViewers int64
	// HLSURL is the LL-HLS playlist while the stream is live. For a
	// followers-only stream it carries a short-lived playback ticket and is
	// only filled for someone allowed to watch.
	HLSURL string
	// FollowersOnly streams can be watched by the creator's followers only.
	FollowersOnly bool
	// Reconnecting is set while a LIVE stream's encoder has dropped and
	// may still come back (ADR 0048).
	Reconnecting bool
}

// Eligibility says whether the caller may go LIVE, and if not, why.
type Eligibility struct {
	Eligible bool
	// Reasons: age_unknown, under_age, account_too_new, active_strike.
	Reasons []string
}

// Eligibility reasons.
const (
	ReasonAgeUnknown    = "age_unknown"
	ReasonUnderAge      = "under_age"
	ReasonAccountTooNew = "account_too_new"
	ReasonActiveStrike  = "active_strike"
)

// StrikeCounter counts a user's strikes that still count (moderation).
type StrikeCounter interface {
	ActiveStrikes(ctx context.Context, userID uuid.UUID) (int64, error)
}

// FollowChecker answers whether follower follows followee (social).
type FollowChecker interface {
	Follows(ctx context.Context, follower, followee uuid.UUID) (bool, error)
}

// Deps are the other modules the live module asks. Any may be nil in
// tests; a nil check is skipped (People, Strikes) or denies (Follows).
type Deps struct {
	People  users.Service
	Strikes StrikeCounter
	Follows FollowChecker
	Blocks  BlockChecker
}

// Setup is a new stream with what the encoder needs. The key is shown once.
type Setup struct {
	Stream    Stream
	IngestURL string
	StreamKey string
}

// ChatMessage is one LIVE chat line.
type ChatMessage struct {
	ID        uuid.UUID
	StreamID  uuid.UUID
	AuthorID  uuid.UUID
	Body      string
	CreatedAt time.Time
	// Gift is set on the line a sent gift posts (ADR 0035).
	Gift *ChatGift
}

// ChatGift describes a gift sent during the stream.
type ChatGift struct {
	ID    uuid.UUID
	Name  string
	Icon  string
	Coins int64 // per gift
	Count int
}

func toChat(r store.LiveChatMessage) ChatMessage {
	m := ChatMessage{ID: r.ID, StreamID: r.StreamID, AuthorID: r.AuthorID, Body: r.Body, CreatedAt: r.CreatedAt}
	if r.GiftID.Valid && r.GiftName != nil && r.GiftIcon != nil {
		m.Gift = &ChatGift{ID: r.GiftID.UUID, Name: *r.GiftName, Icon: *r.GiftIcon, Coins: r.GiftCoins.Int64, Count: int(r.GiftCount.Int32)}
	}
	return m
}

// ChatPage is chat after a cursor, oldest first. Next is the cursor to poll
// with; it is never empty once a message has been seen.
type ChatPage struct {
	Items []ChatMessage
	Next  *string
}

// Admission is the media server's question: may this connection publish?
type Admission struct {
	Direction string // incoming (publish) or outgoing (play)
	Status    string // opening or closing
	URL       string // as the encoder connected, ending in the stream key
}

// Verdict is the answer. NewURL renames the published stream to its ID, so
// the key never appears in playback URLs.
type Verdict struct {
	Allowed bool
	NewURL  string
	Reason  string
}

// Disconnector drops a publisher at the media server (moderator stop).
type Disconnector interface {
	Disconnect(ctx context.Context, streamID uuid.UUID) error
}

// Config is where encoders publish and viewers play.
type Config struct {
	IngestURL   string // e.g. rtmp://live.loop.example:1935/app
	PlaybackURL string // e.g. https://live.loop.example; + /app/<id>/llhls.m3u8
	App         string // media server application name, default "app"
	// Who may go LIVE (OQ-L4 default): MinAge years old, an account at
	// least MinAccountAge old, and no strike that still counts.
	MinAge        int
	MinAccountAge time.Duration
	// TicketKey signs followers-only playback tickets, checked by Admit.
	TicketKey []byte
}

// DefaultMinAge and DefaultMinAccountAge are the OQ-L4 defaults.
const (
	DefaultMinAge        = 18
	DefaultMinAccountAge = 30 * 24 * time.Hour
)

// ReconnectGrace is how long a LIVE stream waits for its encoder to come
// back after a drop before it ends (ADR 0048).
const ReconnectGrace = 30 * time.Second

// TicketTTL is how long a playback ticket opens a stream for.
const TicketTTL = 10 * time.Minute

// Service is the live module's public interface.
// Monitor is the LIVE monitor summary.
type Monitor struct {
	Live            int64
	StoppedLastHour int64
	RecentStops     []Stream
}

// RecentStopsShown is how many recent moderator stops Monitor returns.
const RecentStopsShown = 20

type Service interface {
	// Eligibility says whether the caller may go LIVE.
	Eligibility(ctx context.Context) (Eligibility, error)
	// Create makes a stream for the caller, if eligible. An unused earlier
	// key is retired.
	Create(ctx context.Context, title, topic string, followersOnly bool) (Setup, error)
	Live(ctx context.Context, after *httpx.Cursor, limit int) (httpx.Page[Stream], error)
	Mine(ctx context.Context, after *httpx.Cursor, limit int) (httpx.Page[Stream], error)
	// Search finds streams live now by title or topic, or by creator
	// (creators found by name in search), newest first (ADR 0041).
	Search(ctx context.Context, q string, creators []uuid.UUID, after *httpx.Cursor, limit int) (httpx.Page[Stream], error)
	Get(ctx context.Context, id uuid.UUID) (Stream, error)
	// End is the creator ending their own stream.
	End(ctx context.Context, id uuid.UUID) (Stream, error)
	// Watch records the caller as watching (heartbeat) and returns the stream.
	Watch(ctx context.Context, id uuid.UUID) (Stream, error)
	Chat(ctx context.Context, id uuid.UUID, after *httpx.Cursor, limit int) (ChatPage, error)
	Say(ctx context.Context, id uuid.UUID, body string) (ChatMessage, error)
	// GiftTarget returns the creator of a LIVE stream the caller may
	// watch (404 / 422 stream-not-live otherwise).
	GiftTarget(ctx context.Context, id uuid.UUID) (uuid.UUID, error)
	// AnnounceGift posts a sent gift to the stream's chat (no caller check).
	AnnounceGift(ctx context.Context, streamID, senderID uuid.UUID, g ChatGift) (ChatMessage, error)
	// Stop is a moderator ending a stream (role moderator, recent MFA; audited).
	Stop(ctx context.Context, id uuid.UUID, reason string) (Stream, error)
	// Monitor is the moderators' LIVE overview: streams live now, streams
	// stopped by moderators in the last hour, and the latest stops of the
	// last 24 hours (role moderator, recent MFA).
	Monitor(ctx context.Context, now time.Time) (Monitor, error)
	// Admit answers the media server's admission webhook. No caller identity:
	// the webhook is authenticated by its signature (see webhook.go).
	Admit(ctx context.Context, a Admission) (Verdict, error)
	// InviteBattle invites opponentStream's host to a battle with the
	// caller's stream (ADR 0058).
	InviteBattle(ctx context.Context, streamID, opponentStream uuid.UUID, durationS int) (Battle, error)
	// AnswerBattle accepts, declines or cancels an invite.
	AnswerBattle(ctx context.Context, battleID uuid.UUID, answer string) (Battle, error)
	// StreamBattle is the battle a stream is in, for its viewers.
	StreamBattle(ctx context.Context, streamID uuid.UUID) (Battle, error)
	// FinishBattles ends due battles and expires old invites (job).
	FinishBattles(ctx context.Context, now time.Time) (int, error)
}

// New returns the PostgreSQL-backed service. ingest may be nil (no media
// server API configured): a stop then only refuses reconnects.
func New(pool *pgxpool.Pool, cfg Config, ingest Disconnector, stepUp authz.StepUpPolicy, deps Deps) Service {
	if cfg.App == "" {
		cfg.App = "app"
	}
	if len(cfg.TicketKey) == 0 {
		cfg.TicketKey = make([]byte, 32)
		if _, err := rand.Read(cfg.TicketKey); err != nil {
			panic(err)
		}
	}
	return &service{pool: pool, q: store.New(pool), cfg: cfg, ingest: ingest, stepUp: stepUp, deps: deps}
}

type service struct {
	pool   *pgxpool.Pool
	q      *store.Queries
	cfg    Config
	ingest Disconnector
	stepUp authz.StepUpPolicy
	deps   Deps
}

func hashKey(key string) []byte { h := sha256.Sum256([]byte(key)); return h[:] }

func newKey() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return keyPrefix + base64.RawURLEncoding.EncodeToString(b), nil
}

func (s *service) out(r store.LiveStream, viewers int64) Stream {
	st := Stream{ID: r.ID, CreatorID: r.CreatorID, Title: r.Title, Topic: r.Topic, Status: r.Status, CreatedAt: r.CreatedAt,
		StartedAt: r.StartedAt, EndedAt: r.EndedAt, StopReason: r.StopReason, PeakViewers: int64(r.PeakViewers), FollowersOnly: r.FollowersOnly,
		Reconnecting: r.Status == StatusLive && r.DisconnectedAt != nil}
	if r.Status == StatusLive {
		st.Viewers = viewers
		// A followers-only playlist URL is filled by withTicket for someone
		// allowed to watch.
		if s.cfg.PlaybackURL != "" && !r.FollowersOnly {
			st.HLSURL = strings.TrimRight(s.cfg.PlaybackURL, "/") + "/" + s.cfg.App + "/" + r.ID.String() + "/llhls.m3u8"
		}
	}
	return st
}

func (s *service) withViewers(ctx context.Context, rows []store.LiveStream) ([]Stream, error) {
	ids := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		if r.Status == StatusLive {
			ids = append(ids, r.ID)
		}
	}
	counts := map[uuid.UUID]int64{}
	if len(ids) > 0 {
		cs, err := s.q.CountViewers(ctx, store.CountViewersParams{StreamIds: ids, Since: time.Now().Add(-ViewerWindow)})
		if err != nil {
			return nil, err
		}
		for _, c := range cs {
			counts[c.StreamID] = c.N
		}
	}
	out := make([]Stream, len(rows))
	for i, r := range rows {
		out[i] = s.out(r, counts[r.ID])
	}
	return out, nil
}

func (s *service) one(ctx context.Context, r store.LiveStream) (Stream, error) {
	xs, err := s.withViewers(ctx, []store.LiveStream{r})
	if err != nil {
		return Stream{}, err
	}
	return xs[0], nil
}

// withTicket fills a followers-only stream's playlist URL with a playback
// ticket for viewer, who must already be allowed to watch.
func (s *service) withTicket(st Stream, viewer uuid.UUID, now time.Time) Stream {
	if !st.FollowersOnly || st.Status != StatusLive || s.cfg.PlaybackURL == "" {
		return st
	}
	exp := now.Add(TicketTTL).Unix()
	st.HLSURL = strings.TrimRight(s.cfg.PlaybackURL, "/") + "/" + s.cfg.App + "/" + st.ID.String() + "/llhls.m3u8?" +
		url.Values{"u": {viewer.String()}, "e": {strconv.FormatInt(exp, 10)}, "t": {s.ticket(st.ID, viewer, exp)}}.Encode()
	return st
}

func (s *service) ticket(stream, viewer uuid.UUID, exp int64) string {
	m := hmac.New(sha256.New, s.cfg.TicketKey)
	m.Write([]byte(stream.String() + "|" + viewer.String() + "|" + strconv.FormatInt(exp, 10)))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// validTicket checks a playback ticket from a playlist URL's query.
func (s *service) validTicket(stream uuid.UUID, q url.Values, now time.Time) bool {
	viewer, err := uuid.Parse(q.Get("u"))
	if err != nil {
		return false
	}
	exp, err := strconv.ParseInt(q.Get("e"), 10, 64)
	if err != nil || now.Unix() > exp {
		return false
	}
	return hmac.Equal([]byte(q.Get("t")), []byte(s.ticket(stream, viewer, exp)))
}

// mayWatch reports whether p may watch a followers-only stream of creator.
func (s *service) mayWatch(ctx context.Context, p authz.Principal, followersOnly bool, creator uuid.UUID) (bool, error) {
	if !followersOnly || p.UserID == creator || p.HasRole(authz.RoleModerator) {
		return true, nil
	}
	if s.deps.Follows == nil {
		return false, nil
	}
	return s.deps.Follows.Follows(ctx, p.UserID, creator)
}

func (s *service) Eligibility(ctx context.Context) (Eligibility, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return Eligibility{}, err
	}
	return s.eligibility(ctx, p, time.Now())
}

func (s *service) eligibility(ctx context.Context, p authz.Principal, now time.Time) (Eligibility, error) {
	var out Eligibility
	if s.cfg.MinAge > 0 {
		switch age, ok := p.Age(now); {
		case !ok:
			out.Reasons = append(out.Reasons, ReasonAgeUnknown)
		case age < s.cfg.MinAge:
			out.Reasons = append(out.Reasons, ReasonUnderAge)
		}
	}
	if s.cfg.MinAccountAge > 0 && s.deps.People != nil {
		u, err := s.deps.People.Get(ctx, p.UserID)
		if err != nil {
			return Eligibility{}, err
		}
		if now.Sub(u.CreatedAt) < s.cfg.MinAccountAge {
			out.Reasons = append(out.Reasons, ReasonAccountTooNew)
		}
	}
	if s.deps.Strikes != nil {
		n, err := s.deps.Strikes.ActiveStrikes(ctx, p.UserID)
		if err != nil {
			return Eligibility{}, err
		}
		if n > 0 {
			out.Reasons = append(out.Reasons, ReasonActiveStrike)
		}
	}
	out.Eligible = len(out.Reasons) == 0
	return out, nil
}

func trimmed(v string, field string, min, max int) (string, *httpx.FieldError) {
	v = strings.TrimSpace(v)
	if n := utf8.RuneCountInString(v); n < min || n > max {
		return v, &httpx.FieldError{Field: field, Message: "must be " + strconv.Itoa(min) + " to " + strconv.Itoa(max) + " characters"}
	}
	return v, nil
}

func (s *service) Create(ctx context.Context, title, topic string, followersOnly bool) (Setup, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return Setup{}, err
	}
	if err := authz.RequireNotRestricted(ctx); err != nil {
		return Setup{}, err
	}
	var fields []httpx.FieldError
	title, fe := trimmed(title, "title", 1, 100)
	if fe != nil {
		fields = append(fields, *fe)
	}
	topic, fe = trimmed(topic, "topic", 0, 30)
	if fe != nil {
		fields = append(fields, *fe)
	}
	if len(fields) > 0 {
		return Setup{}, httpx.Validation("", fields...)
	}
	if s.cfg.IngestURL == "" {
		return Setup{}, httpx.Unprocessable("live-unavailable", "LIVE is not available", "this server has no LIVE media server configured")
	}
	el, err := s.eligibility(ctx, p, time.Now())
	if err != nil {
		return Setup{}, err
	}
	if !el.Eligible {
		return Setup{}, httpx.Unprocessable("live-not-eligible", "Not eligible to go LIVE",
			"going LIVE needs a birth date showing 18 or older, an account at least 30 days old and no active strike ("+strings.Join(el.Reasons, ", ")+")")
	}
	key, err := newKey()
	if err != nil {
		return Setup{}, err
	}
	var out store.LiveStream
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		open, err := q.OpenStreamByCreatorForUpdate(ctx, p.UserID)
		switch {
		case err == nil && open.Status == StatusLive:
			return httpx.Conflict("you are already LIVE; end that stream first")
		case err == nil: // an unused key: retire it
			if _, err := q.EndStream(ctx, store.EndStreamParams{ID: open.ID, Status: StatusEnded}); err != nil {
				return err
			}
		case !errors.Is(err, pgx.ErrNoRows):
			return err
		}
		out, err = q.InsertStream(ctx, store.InsertStreamParams{ID: uuid.New(), CreatorID: p.UserID, Title: title, Topic: topic, KeyHash: hashKey(key), FollowersOnly: followersOnly})
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "23505" { // a concurrent create won
			return httpx.Conflict("another stream was created at the same time")
		}
		return err
	})
	if err != nil {
		return Setup{}, err
	}
	return Setup{Stream: s.withTicket(s.out(out, 0), p.UserID, time.Now()), IngestURL: strings.TrimRight(s.cfg.IngestURL, "/"), StreamKey: key}, nil
}

func (s *service) page(ctx context.Context, rows []store.LiveStream, limit int, key func(Stream) httpx.Cursor) (httpx.Page[Stream], error) {
	xs, err := s.withViewers(ctx, rows)
	if err != nil {
		return httpx.Page[Stream]{}, err
	}
	return httpx.BuildPage(xs, limit, key), nil
}

func (s *service) Live(ctx context.Context, after *httpx.Cursor, limit int) (httpx.Page[Stream], error) {
	if _, err := authz.FromContext(ctx); err != nil {
		return httpx.Page[Stream]{}, err
	}
	arg := store.ListLiveStreamsParams{RowLimit: httpx.RowLimit(limit)}
	if after != nil {
		arg.AfterAt, arg.AfterID = &after.At, uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.q.ListLiveStreams(ctx, arg)
	if err != nil {
		return httpx.Page[Stream]{}, err
	}
	return s.page(ctx, rows, limit, func(x Stream) httpx.Cursor { return httpx.Cursor{At: *x.StartedAt, ID: x.ID} })
}

func (s *service) Search(ctx context.Context, q string, creators []uuid.UUID, after *httpx.Cursor, limit int) (httpx.Page[Stream], error) {
	if _, err := authz.FromContext(ctx); err != nil {
		return httpx.Page[Stream]{}, err
	}
	if creators == nil {
		creators = []uuid.UUID{}
	}
	q = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.TrimSpace(q))
	arg := store.SearchLiveStreamsParams{Q: q, CreatorIds: creators, RowLimit: httpx.RowLimit(limit)}
	if after != nil {
		arg.AfterAt, arg.AfterID = &after.At, uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.q.SearchLiveStreams(ctx, arg)
	if err != nil {
		return httpx.Page[Stream]{}, err
	}
	return s.page(ctx, rows, limit, func(x Stream) httpx.Cursor { return httpx.Cursor{At: *x.StartedAt, ID: x.ID} })
}

func (s *service) Mine(ctx context.Context, after *httpx.Cursor, limit int) (httpx.Page[Stream], error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return httpx.Page[Stream]{}, err
	}
	arg := store.ListCreatorStreamsParams{CreatorID: p.UserID, RowLimit: httpx.RowLimit(limit)}
	if after != nil {
		arg.AfterAt, arg.AfterID = &after.At, uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.q.ListCreatorStreams(ctx, arg)
	if err != nil {
		return httpx.Page[Stream]{}, err
	}
	return s.page(ctx, rows, limit, func(x Stream) httpx.Cursor { return httpx.Cursor{At: x.CreatedAt, ID: x.ID} })
}

// visible loads a stream the caller may see: anyone signed in sees a
// stream once it has started; before that only its creator does.
func (s *service) visible(ctx context.Context, id uuid.UUID) (authz.Principal, store.LiveStream, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return p, store.LiveStream{}, err
	}
	r, err := s.q.GetStream(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && r.StartedAt == nil && r.CreatorID != p.UserID) {
		return p, r, httpx.NotFound("")
	}
	if err != nil {
		return p, r, err
	}
	ok, err := s.mayWatch(ctx, p, r.FollowersOnly, r.CreatorID)
	if err != nil {
		return p, r, err
	}
	if !ok {
		return p, r, httpx.Forbidden("this LIVE is for the creator's followers; follow them to watch")
	}
	return p, r, nil
}

func (s *service) Get(ctx context.Context, id uuid.UUID) (Stream, error) {
	p, r, err := s.visible(ctx, id)
	if err != nil {
		return Stream{}, err
	}
	st, err := s.one(ctx, r)
	return s.withTicket(st, p.UserID, time.Now()), err
}

func (s *service) End(ctx context.Context, id uuid.UUID) (Stream, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return Stream{}, err
	}
	var out store.LiveStream
	wasLive := false
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		r, err := q.GetStreamForUpdate(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && r.CreatorID != p.UserID) {
			return httpx.NotFound("")
		}
		if err != nil {
			return err
		}
		if r.Status == StatusEnded || r.Status == StatusStopped {
			out = r // already over
			return nil
		}
		wasLive = r.Status == StatusLive
		if out, err = q.EndStream(ctx, store.EndStreamParams{ID: id, Status: StatusEnded}); err != nil {
			return err
		}
		return ended(ctx, tx, out)
	})
	if err != nil {
		return Stream{}, err
	}
	if wasLive && s.ingest != nil {
		_ = s.ingest.Disconnect(ctx, id) // best effort: a reconnect is refused anyway
	}
	return s.one(ctx, out)
}

func ended(ctx context.Context, tx pgx.Tx, r store.LiveStream) error {
	if r.StartedAt == nil {
		return nil // never went live: nothing to announce
	}
	_, err := events.Write(ctx, tx, events.Event{Subject: events.SubjectLiveEnded, Payload: map[string]any{
		"stream_id": r.ID, "creator_id": r.CreatorID, "status": r.Status}})
	return err
}

func (s *service) liveStream(ctx context.Context, id uuid.UUID) (authz.Principal, store.LiveStream, error) {
	p, r, err := s.visible(ctx, id)
	if err != nil {
		return p, r, err
	}
	if r.Status != StatusLive {
		return p, r, httpx.Unprocessable("stream-not-live", "Stream is not LIVE", "this stream is not LIVE right now")
	}
	return p, r, nil
}

func (s *service) Watch(ctx context.Context, id uuid.UUID) (Stream, error) {
	p, r, err := s.visible(ctx, id)
	if err != nil {
		return Stream{}, err
	}
	if r.Status == StatusLive {
		if err := s.q.TouchViewer(ctx, store.TouchViewerParams{StreamID: id, UserID: p.UserID}); err != nil {
			return Stream{}, err
		}
	}
	st, err := s.one(ctx, r)
	if err != nil {
		return Stream{}, err
	}
	if st.Viewers > st.PeakViewers {
		if err := s.q.RaisePeak(ctx, store.RaisePeakParams{ID: id, N: int32(min(st.Viewers, 1<<31-1))}); err != nil { // #nosec G115 -- clamped
			return Stream{}, err
		}
		st.PeakViewers = st.Viewers
	}
	return s.withTicket(st, p.UserID, time.Now()), nil
}

func (s *service) Chat(ctx context.Context, id uuid.UUID, after *httpx.Cursor, limit int) (ChatPage, error) {
	if _, _, err := s.visible(ctx, id); err != nil {
		return ChatPage{}, err
	}
	arg := store.ListChatParams{StreamID: id, RowLimit: int32(limit)} // #nosec G115 -- PageSize caps limit at 100
	if after != nil {
		arg.AfterAt, arg.AfterID = &after.At, uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.q.ListChat(ctx, arg)
	if err != nil {
		return ChatPage{}, err
	}
	out := ChatPage{Items: make([]ChatMessage, len(rows))}
	for i, r := range rows {
		out.Items[i] = toChat(r)
	}
	switch {
	case len(rows) > 0:
		last := rows[len(rows)-1]
		c := httpx.EncodeCursor(httpx.Cursor{At: last.CreatedAt, ID: last.ID})
		out.Next = &c
	case after != nil:
		c := httpx.EncodeCursor(*after)
		out.Next = &c
	}
	return out, nil
}

func (s *service) Say(ctx context.Context, id uuid.UUID, body string) (ChatMessage, error) {
	body, fe := trimmed(body, "body", 1, 200)
	if fe != nil {
		return ChatMessage{}, httpx.Validation("", *fe)
	}
	p, _, err := s.liveStream(ctx, id)
	if err != nil {
		return ChatMessage{}, err
	}
	n, err := s.q.CountRecentChat(ctx, store.CountRecentChatParams{StreamID: id, AuthorID: p.UserID, Since: time.Now().Add(-ChatWindow)})
	if err != nil {
		return ChatMessage{}, err
	}
	if n >= ChatBurst {
		return ChatMessage{}, httpx.Unprocessable("chat-too-fast", "Slow down", "you can send 5 messages every 10 seconds")
	}
	m, err := s.q.InsertChat(ctx, store.InsertChatParams{ID: uuid.New(), StreamID: id, AuthorID: p.UserID, Body: body})
	if err != nil {
		return ChatMessage{}, err
	}
	return toChat(m), nil
}

// GiftTarget checks that the caller may watch a LIVE stream and returns
// its creator, for the coins module before a gift is sent (ADR 0035).
func (s *service) GiftTarget(ctx context.Context, id uuid.UUID) (uuid.UUID, error) {
	_, r, err := s.liveStream(ctx, id)
	return r.CreatorID, err
}

// AnnounceGift posts a sent gift to the stream's chat. The coins module
// calls it after the gift's money moved; it does not check the caller.
func (s *service) AnnounceGift(ctx context.Context, streamID, senderID uuid.UUID, g ChatGift) (ChatMessage, error) {
	body := "sent " + g.Name
	if g.Count > 1 {
		body += " x" + strconv.Itoa(g.Count)
	}
	m, err := s.q.InsertGiftChat(ctx, store.InsertGiftChatParams{ID: uuid.New(), StreamID: streamID, AuthorID: senderID, Body: body,
		GiftID: uuid.NullUUID{UUID: g.ID, Valid: true}, GiftName: &g.Name, GiftIcon: &g.Icon,
		GiftCoins: pgtype.Int8{Int64: g.Coins, Valid: true}, GiftCount: pgtype.Int4{Int32: int32(g.Count), Valid: true}}) // #nosec G115 -- count is 1 to 99
	if err != nil {
		return ChatMessage{}, err
	}
	// During a battle the gift's coins count for this stream's side.
	if err := s.q.AddBattleScore(ctx, store.AddBattleScoreParams{StreamID: streamID, Coins: g.Coins * int64(g.Count)}); err != nil {
		return ChatMessage{}, err
	}
	return toChat(m), nil
}

func (s *service) Stop(ctx context.Context, id uuid.UUID, reason string) (Stream, error) {
	p, err := authz.RequireRole(ctx, authz.RoleModerator)
	if err != nil {
		return Stream{}, err
	}
	if err := s.stepUp.Check(p); err != nil {
		return Stream{}, err
	}
	reason, fe := trimmed(reason, "reason", 1, 500)
	if fe != nil {
		return Stream{}, httpx.Validation("", *fe)
	}
	var out store.LiveStream
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		r, err := q.GetStreamForUpdate(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("")
		}
		if err != nil {
			return err
		}
		if r.Status == StatusStopped {
			out = r // same decision again
			return nil
		}
		if r.Status != StatusLive {
			return httpx.Conflict("only a LIVE stream can be stopped")
		}
		if out, err = q.EndStream(ctx, store.EndStreamParams{ID: id, Status: StatusStopped, StoppedBy: uuid.NullUUID{UUID: p.UserID, Valid: true},
			StopReason: reason}); err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Entry{ActorID: p.UserID, Action: "live.stopped", SubjectType: "live_stream", SubjectID: id,
			Details: map[string]any{"creator_id": r.CreatorID.String(), "reason": reason}}); err != nil {
			return err
		}
		return ended(ctx, tx, out)
	})
	if err != nil {
		return Stream{}, err
	}
	if s.ingest != nil {
		_ = s.ingest.Disconnect(ctx, id) // reconnects are refused regardless
	}
	return s.one(ctx, out)
}

// streamName is the last path segment of a media server URL.
func streamName(raw string) (*url.URL, string, bool) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, "", false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return nil, "", false
	}
	return u, parts[1], true
}

func (s *service) Admit(ctx context.Context, a Admission) (Verdict, error) {
	if a.Direction != "incoming" {
		return s.admitPlayback(ctx, a)
	}
	u, name, ok := streamName(a.URL)
	if !ok {
		return Verdict{Reason: "malformed url"}, nil
	}
	if a.Status == "closing" {
		return Verdict{Allowed: true}, s.closed(ctx, name)
	}
	if !strings.HasPrefix(name, keyPrefix) {
		return Verdict{Reason: "unknown stream key"}, nil
	}
	var v Verdict
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		r, err := q.GetStreamByKeyForUpdate(ctx, hashKey(name))
		if errors.Is(err, pgx.ErrNoRows) {
			v.Reason = "unknown stream key"
			return nil
		}
		if err != nil {
			return err
		}
		if r.Status != StatusCreated && r.Status != StatusLive {
			v.Reason = "stream " + r.Status
			return nil
		}
		first := r.StartedAt == nil
		if r, err = q.StartStream(ctx, r.ID); err != nil {
			return err
		}
		if first {
			if _, err := events.Write(ctx, tx, events.Event{Subject: events.SubjectLiveStarted, Payload: map[string]any{
				"stream_id": r.ID, "creator_id": r.CreatorID, "title": r.Title}}); err != nil {
				return err
			}
		}
		nu := *u
		nu.Path = "/" + strings.Split(strings.Trim(u.Path, "/"), "/")[0] + "/" + r.ID.String()
		nu.RawQuery = ""
		v = Verdict{Allowed: true, NewURL: nu.String()}
		return nil
	})
	return v, err
}

// admitPlayback lets anyone play a public stream (ADR 0020, OQ-V2); a
// followers-only stream needs a valid playback ticket in the playlist URL.
func (s *service) admitPlayback(ctx context.Context, a Admission) (Verdict, error) {
	if a.Status == "closing" {
		return Verdict{Allowed: true}, nil
	}
	u, err := url.Parse(a.URL)
	if err != nil {
		return Verdict{Reason: "malformed url"}, nil
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 {
		return Verdict{Reason: "malformed url"}, nil
	}
	id, err := uuid.Parse(parts[1])
	if err != nil {
		return Verdict{Reason: "unknown stream"}, nil
	}
	r, err := s.q.GetStream(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Verdict{Reason: "unknown stream"}, nil
	}
	if err != nil {
		return Verdict{}, err
	}
	if r.FollowersOnly && !s.validTicket(id, u.Query(), time.Now()) {
		return Verdict{Reason: "followers only"}, nil
	}
	return Verdict{Allowed: true}, nil
}

// closed marks a LIVE stream whose encoder disconnected. It stays LIVE
// for ReconnectGrace, so the phone can reconnect with the same key after
// a network drop; EndDropped ends it after that. The closing URL may
// carry the key or, after renaming, the stream ID.
func (s *service) closed(ctx context.Context, name string) error {
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		var r store.LiveStream
		var err error
		if id, perr := uuid.Parse(name); perr == nil {
			r, err = q.GetStreamForUpdate(ctx, id)
		} else {
			r, err = q.GetStreamByKeyForUpdate(ctx, hashKey(name))
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil || r.Status != StatusLive {
			return err
		}
		_, err = q.MarkDisconnected(ctx, r.ID)
		return err
	})
}

// EndDropped ends LIVE streams whose encoder has been gone for longer
// than grace. core-api runs it every few seconds.
func EndDropped(ctx context.Context, pool *pgxpool.Pool, now time.Time, grace time.Duration) (int, error) {
	n := 0
	err := db.InTx(ctx, pool, func(tx pgx.Tx) error {
		rows, err := store.New(tx).EndDropped(ctx, now.Add(-grace))
		if err != nil {
			return err
		}
		for _, r := range rows {
			if err := ended(ctx, tx, r); err != nil {
				return err
			}
		}
		n = len(rows)
		return nil
	})
	return n, err
}

func (s *service) Monitor(ctx context.Context, now time.Time) (Monitor, error) {
	p, err := authz.RequireRole(ctx, authz.RoleModerator)
	if err != nil {
		return Monitor{}, err
	}
	if err := s.stepUp.Check(p); err != nil {
		return Monitor{}, err
	}
	hour, day := now.Add(-time.Hour), now.Add(-24*time.Hour)
	c, err := s.q.LiveMonitorCounts(ctx, &hour)
	if err != nil {
		return Monitor{}, err
	}
	rows, err := s.q.ListRecentStops(ctx, store.ListRecentStopsParams{Since: &day, RowLimit: RecentStopsShown})
	if err != nil {
		return Monitor{}, err
	}
	stops, err := s.withViewers(ctx, rows)
	if err != nil {
		return Monitor{}, err
	}
	return Monitor{Live: c.Live, StoppedLastHour: c.Stopped, RecentStops: stops}, nil
}
