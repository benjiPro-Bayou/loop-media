package live

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benjipro-bayou/loop-media/backend/internal/live/store"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/db"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// LIVE battles (ADR 0058). A host who is LIVE invites another LIVE host;
// once accepted, both streams show side by side for 1, 3 or 5 minutes and
// the coins of gifts sent to each side are its score. Higher score wins.

// Battle statuses.
const (
	BattleInvited   = "invited"
	BattleActive    = "active"
	BattleEnded     = "ended"
	BattleDeclined  = "declined"
	BattleCancelled = "cancelled"
	BattleExpired   = "expired"
)

// Battle limits.
const (
	// InviteTTL is how long an invite waits for an answer.
	InviteTTL = 30 * time.Second
	// ResultShown is how long an ended battle's result stays on screen.
	ResultShown = time.Minute
)

// BattleDurations are the lengths a host can pick, in seconds.
var BattleDurations = []int{60, 180, 300}

// BattleSide is one host in a battle.
type BattleSide struct {
	StreamID uuid.UUID
	HostID   uuid.UUID
	Score    int64
	// HLSURL is the side's LL-HLS playlist while the battle runs.
	HLSURL string
}

// Battle is a LIVE battle as clients see it.
type Battle struct {
	ID        uuid.UUID
	Status    string
	DurationS int
	Inviter   BattleSide
	Invitee   BattleSide
	// Winner is inviter, invitee or draw once ended.
	Winner    string
	CreatedAt time.Time
	StartedAt *time.Time
	EndsAt    *time.Time
	EndedAt   *time.Time
}

// BlockChecker answers whether either user blocked the other (social).
type BlockChecker interface {
	Blocked(ctx context.Context, a, b uuid.UUID) (bool, error)
}

func (s *service) battleOut(b store.LiveBattle) Battle {
	out := Battle{ID: b.ID, Status: b.Status, DurationS: int(b.DurationS), CreatedAt: b.CreatedAt, StartedAt: b.StartedAt, EndsAt: b.EndsAt, EndedAt: b.EndedAt,
		Inviter: BattleSide{StreamID: b.InviterStream, HostID: b.InviterID, Score: b.InviterScore},
		Invitee: BattleSide{StreamID: b.InviteeStream, HostID: b.InviteeID, Score: b.InviteeScore}}
	if b.Winner != nil {
		out.Winner = *b.Winner
	}
	if b.Status == BattleActive && s.cfg.PlaybackURL != "" {
		// Battles are between public streams, so the plain playlist works.
		out.Inviter.HLSURL = s.playlist(b.InviterStream)
		out.Invitee.HLSURL = s.playlist(b.InviteeStream)
	}
	return out
}

func (s *service) playlist(id uuid.UUID) string {
	return trimSlash(s.cfg.PlaybackURL) + "/" + s.cfg.App + "/" + id.String() + "/llhls.m3u8"
}

func trimSlash(u string) string {
	for len(u) > 0 && u[len(u)-1] == '/' {
		u = u[:len(u)-1]
	}
	return u
}

// lockPair locks two streams in id order, so two invites cannot deadlock.
func lockPair(ctx context.Context, q *store.Queries, a, b uuid.UUID) (store.LiveStream, store.LiveStream, error) {
	first, second := a, b
	if b.String() < a.String() {
		first, second = b, a
	}
	r1, err := q.GetStreamForUpdate(ctx, first)
	if err != nil {
		return store.LiveStream{}, store.LiveStream{}, err
	}
	r2, err := q.GetStreamForUpdate(ctx, second)
	if err != nil {
		return store.LiveStream{}, store.LiveStream{}, err
	}
	if first == a {
		return r1, r2, nil
	}
	return r2, r1, nil
}

func (s *service) InviteBattle(ctx context.Context, streamID, opponentStream uuid.UUID, durationS int) (Battle, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return Battle{}, err
	}
	if durationS == 0 {
		durationS = 300
	}
	if !slices.Contains(BattleDurations, durationS) {
		return Battle{}, httpx.Validation("", httpx.FieldError{Field: "duration_s", Message: "must be 60, 180 or 300"})
	}
	if streamID == opponentStream {
		return Battle{}, httpx.Unprocessable("self-action", "Not allowed on yourself", "pick another host's LIVE")
	}
	var out store.LiveBattle
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		mine, theirs, err := lockPair(ctx, q, streamID, opponentStream)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("")
		}
		if err != nil {
			return err
		}
		if mine.CreatorID != p.UserID {
			return httpx.NotFound("")
		}
		if mine.Status != StatusLive || theirs.Status != StatusLive || theirs.StartedAt == nil {
			return httpx.Unprocessable("not-live", "Both hosts must be LIVE", "a battle starts between two LIVE streams")
		}
		if mine.FollowersOnly || theirs.FollowersOnly {
			return httpx.Unprocessable("followers-only", "Followers-only LIVE", "battles are between LIVE streams everyone can watch")
		}
		if theirs.CreatorID == p.UserID {
			return httpx.Unprocessable("self-action", "Not allowed on yourself", "pick another host's LIVE")
		}
		if s.deps.Blocks != nil {
			blocked, err := s.deps.Blocks.Blocked(ctx, p.UserID, theirs.CreatorID)
			if err != nil {
				return err
			}
			if blocked {
				return httpx.NotFound("")
			}
		}
		for _, id := range []uuid.UUID{mine.ID, theirs.ID} {
			if _, err := q.OpenBattleForStream(ctx, id); err == nil {
				return httpx.Conflict("one of these LIVEs is already in a battle or has an invite waiting")
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		out, err = q.InsertBattle(ctx, store.InsertBattleParams{ID: uuid.New(), InviterStream: mine.ID, InviteeStream: theirs.ID,
			InviterID: mine.CreatorID, InviteeID: theirs.CreatorID, DurationS: int32(durationS)}) // #nosec G115 -- 60, 180 or 300
		return err
	})
	if err != nil {
		return Battle{}, err
	}
	return s.battleOut(out), nil
}

// AnswerBattle is the invitee's accept or decline, or the inviter's cancel.
func (s *service) AnswerBattle(ctx context.Context, battleID uuid.UUID, answer string) (Battle, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return Battle{}, err
	}
	var out store.LiveBattle
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		b, err := q.GetBattleForUpdate(ctx, battleID)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && b.InviterID != p.UserID && b.InviteeID != p.UserID) {
			return httpx.NotFound("")
		}
		if err != nil {
			return err
		}
		allowed := (answer == "cancel" && b.InviterID == p.UserID) || ((answer == "accept" || answer == "decline") && b.InviteeID == p.UserID)
		if !allowed {
			return httpx.Forbidden("only the invited host can accept or decline, and only the inviting host can cancel")
		}
		want := map[string]string{"accept": BattleActive, "decline": BattleDeclined, "cancel": BattleCancelled}[answer]
		if b.Status != BattleInvited {
			if b.Status == want {
				out = b // same answer again
				return nil
			}
			return httpx.Conflict("this battle invite was already answered or has expired")
		}
		if time.Since(b.CreatedAt) > InviteTTL {
			return httpx.Conflict("this battle invite has expired")
		}
		if answer != "accept" {
			out, err = q.SetBattleStatus(ctx, store.SetBattleStatusParams{ID: b.ID, Status: want})
			return err
		}
		inviter, invitee, err := lockPair(ctx, q, b.InviterStream, b.InviteeStream)
		if err != nil {
			return err
		}
		if inviter.Status != StatusLive || invitee.Status != StatusLive {
			return httpx.Unprocessable("not-live", "Both hosts must be LIVE", "the other LIVE has ended")
		}
		if out, err = q.StartBattle(ctx, store.StartBattleParams{ID: b.ID, Now: time.Now().UTC()}); err != nil {
			return err
		}
		_, err = events.Write(ctx, tx, events.Event{Subject: events.SubjectBattleStarted, Payload: map[string]any{
			"battle_id": out.ID, "inviter_stream": out.InviterStream, "invitee_stream": out.InviteeStream, "ends_at": out.EndsAt}})
		return err
	})
	if err != nil {
		return Battle{}, err
	}
	return s.battleOut(out), nil
}

// StreamBattle returns the battle a stream is in: an invite, the running
// battle, or one that ended within ResultShown. 404 when there is none.
func (s *service) StreamBattle(ctx context.Context, streamID uuid.UUID) (Battle, error) {
	if _, _, err := s.visible(ctx, streamID); err != nil {
		return Battle{}, err
	}
	b, err := s.q.LatestBattleForStream(ctx, streamID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Battle{}, httpx.NotFound("no battle on this LIVE")
	}
	if err != nil {
		return Battle{}, err
	}
	switch {
	case b.Status == BattleInvited && time.Since(b.CreatedAt) <= InviteTTL:
	case b.Status == BattleActive:
	case b.Status == BattleEnded && b.EndedAt != nil && time.Since(*b.EndedAt) <= ResultShown:
	default:
		return Battle{}, httpx.NotFound("no battle on this LIVE")
	}
	return s.battleOut(b), nil
}

// FinishBattles ends battles that are due and expires old invites. A job
// runs it every few seconds.
func (s *service) FinishBattles(ctx context.Context, now time.Time) (int, error) {
	var n int
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		rows, err := s.q.WithTx(tx).FinishBattles(ctx, store.FinishBattlesParams{Now: now, InviteBefore: now.Add(-InviteTTL)})
		if err != nil {
			return err
		}
		n = len(rows)
		for _, b := range rows {
			if b.Status != BattleEnded {
				continue
			}
			if _, err := events.Write(ctx, tx, events.Event{Subject: events.SubjectBattleEnded, Payload: map[string]any{
				"battle_id": b.ID, "inviter_id": b.InviterID, "invitee_id": b.InviteeID, "winner": *b.Winner,
				"inviter_score": b.InviterScore, "invitee_score": b.InviteeScore}}); err != nil {
				return err
			}
		}
		return nil
	})
	return n, err
}
