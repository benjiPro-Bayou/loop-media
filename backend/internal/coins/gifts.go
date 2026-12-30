package coins

import (
	"context"
	"errors"
	"log/slog"
	"math/big"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/coins/store"
	"github.com/benjipro-bayou/loop-media/backend/internal/live"
	"github.com/benjipro-bayou/loop-media/backend/internal/payments"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/db"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// LIVE gifts (ADR 0035). A viewer spends coins on a gift during a stream;
// the creator gets one diamond per coin. Diamonds are worth the creator's
// share (EarningsCurrency, ShareMinorNum/ShareMinorDen minor units per
// diamond: 0.005 USD), held for EarningsHold, then added to the creator's
// payee balance, which finance pays out with the existing payouts.

// Creator share of a gift: 1 diamond = ShareMinorNum/ShareMinorDen minor
// units of EarningsCurrency (half a US cent, 50% after store fees).
const (
	EarningsCurrency = "USD"
	ShareMinorNum    = 1
	ShareMinorDen    = 2
)

// DefaultEarningsHold is how long gift earnings wait before they can be
// paid out, so refunds and chargebacks can still reverse them (R2-4).
const DefaultEarningsHold = 7 * 24 * time.Hour

// MaxGiftCount is the most gifts of one kind sent at once.
const MaxGiftCount = 99

// Streams is what gifts need from the live module.
type Streams interface {
	GiftTarget(ctx context.Context, id uuid.UUID) (uuid.UUID, error)
	AnnounceGift(ctx context.Context, streamID, senderID uuid.UUID, g live.ChatGift) (live.ChatMessage, error)
}

// Gift is one entry of the gift catalogue.
type Gift struct {
	ID    uuid.UUID
	Name  string
	Icon  string // Material Symbols name
	Coins int64
}

// GiftSend is a gift someone sent: during a LIVE stream, or for a comment.
type GiftSend struct {
	ID       uuid.UUID
	SenderID uuid.UUID
	// CreatorID is who receives it: the LIVE creator or the comment's author.
	CreatorID uuid.UUID
	// StreamID is set for LIVE gifts, VideoID and CommentID for comment gifts.
	StreamID  *uuid.UUID
	VideoID   *uuid.UUID
	CommentID *uuid.UUID
	GiftID    uuid.UUID
	Count     int
	Coins     int64
	CreatedAt time.Time
	// ReleaseAt is when the creator's earnings from it can be paid out.
	ReleaseAt time.Time
	// Balance is the sender's coins after the gift (on send only).
	Balance int64
}

// Earnings is what a creator earned from gifts.
type Earnings struct {
	Currency string
	Gifts    int64
	Diamonds int64
	// OnHold is earnings still in the hold, in minor units.
	OnHold int64
	// Released is earnings that left the hold, all time.
	Released int64
	// Available is the creator's payee balance now (what payouts can pay).
	Available int64
}

// Option configures the coins service.
type Option func(*service)

// WithStreams lets the service send gifts during LIVE streams.
func WithStreams(s Streams) Option { return func(sv *service) { sv.streams = s } }

// WithEarningsHold changes the earnings hold (tests use 0).
func WithEarningsHold(d time.Duration) Option { return func(sv *service) { sv.hold = d } }

// creatorShare is floor(diamonds x share) in minor units.
func creatorShare(diamonds int64) int64 {
	return diamonds * ShareMinorNum / ShareMinorDen
}

// mulDiv is a*b/c without overflow (floor), for c > 0.
func mulDiv(a, b, c int64) int64 {
	r := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
	return r.Quo(r, big.NewInt(c)).Int64()
}

func (s *service) Gifts(ctx context.Context) ([]Gift, error) {
	if _, err := authz.FromContext(ctx); err != nil {
		return nil, err
	}
	rows, err := s.q.ListActiveGifts(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Gift, len(rows))
	for i, r := range rows {
		out[i] = Gift{ID: r.ID, Name: r.Name, Icon: r.Icon, Coins: r.Coins}
	}
	return out, nil
}

func (s *service) SendGift(ctx context.Context, streamID, giftID uuid.UUID, count int) (GiftSend, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return GiftSend{}, err
	}
	if err := checkCount(count); err != nil {
		return GiftSend{}, err
	}
	if s.streams == nil {
		return GiftSend{}, httpx.Unprocessable("gifts-unavailable", "Gifts are not available", "this server has no LIVE streaming")
	}
	creator, err := s.streams.GiftTarget(ctx, streamID)
	if err != nil {
		return GiftSend{}, err
	}
	if creator == p.UserID {
		return GiftSend{}, httpx.Unprocessable("gift-to-self", "You can't send yourself a gift", "gifts go to the creator of someone else's stream")
	}
	g, err := s.giftOnSale(ctx, giftID)
	if err != nil {
		return GiftSend{}, err
	}
	out, err := s.spend(ctx, p.UserID, giftTarget{to: creator, stream: uuid.NullUUID{UUID: streamID, Valid: true}}, g, count, nil)
	if err != nil {
		return GiftSend{}, err
	}
	if _, err := s.streams.AnnounceGift(ctx, streamID, p.UserID, live.ChatGift{ID: g.ID, Name: g.Name, Icon: g.Icon, Coins: g.Coins, Count: count}); err != nil {
		// The gift and its money stand; only the chat line is missing.
		slog.ErrorContext(ctx, "coins: gift not announced in chat", "gift_send", out.ID, "err", err)
	}
	return out, nil
}

func checkCount(count int) error {
	if count < 1 || count > MaxGiftCount {
		return httpx.Validation("", httpx.FieldError{Field: "count", Message: "must be 1 to 99"})
	}
	return nil
}

func (s *service) giftOnSale(ctx context.Context, id uuid.UUID) (store.CoinsGift, error) {
	g, err := s.q.GetGift(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !g.Active) {
		return g, httpx.Validation("", httpx.FieldError{Field: "gift_id", Message: "is not a gift on sale"})
	}
	return g, err
}

// giftTarget is who receives a gift and what it is for.
type giftTarget struct {
	to                     uuid.UUID
	stream, video, comment uuid.NullUUID
}

// spend takes count gifts out of sender's wallet and credits the receiver's
// earnings, on hold. also, if set, runs in the same transaction.
func (s *service) spend(ctx context.Context, sender uuid.UUID, to giftTarget, g store.CoinsGift, count int, also func(tx pgx.Tx, send store.CoinsGiftSend) error) (GiftSend, error) {
	creator, total := to.to, g.Coins*int64(count)
	now := s.now()
	var out GiftSend
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		bal, err := walletBalance(ctx, tx, sender)
		if err != nil {
			return err
		}
		if bal < total {
			return httpx.Unprocessable("insufficient-coins", "Not enough coins", "buy more coins to send this gift")
		}
		send, err := q.InsertGiftSend(ctx, store.InsertGiftSendParams{ID: uuid.New(), SenderID: sender, CreatorID: creator,
			StreamID: to.stream, VideoID: to.video, CommentID: to.comment, GiftID: g.ID, Count: int32(count), Coins: total, ReleaseAt: now.Add(s.hold)}) // #nosec G115 -- count is 1 to 99
		if err != nil {
			return err
		}
		// Coins: from the sender's wallet to coins spent.
		if err := payments.PostTx(ctx, tx, "gift_sent", send.ID, sender, payments.CoinCurrency,
			payments.Leg{Code: payments.AccountCoinWallet, Owner: sender, Amount: total},
			payments.Leg{Code: payments.AccountCoinSpent, Amount: -total}); err != nil {
			return err
		}
		// Money: the share of what the sender paid for these coins becomes
		// revenue, per currency they paid in.
		liab, err := payments.OwnerBalancesTx(ctx, tx, payments.AccountCoinLiability, sender)
		if err != nil {
			return err
		}
		currencies := make([]string, 0, len(liab))
		for c := range liab {
			currencies = append(currencies, c)
		}
		sort.Strings(currencies)
		for _, c := range currencies {
			held := -liab[c]
			if held <= 0 {
				continue
			}
			release := held
			if total < bal {
				release = mulDiv(held, total, bal)
			}
			if err := payments.PostTx(ctx, tx, "gift_sent", send.ID, sender, c,
				payments.Leg{Code: payments.AccountCoinLiability, Owner: sender, Amount: release},
				payments.Leg{Code: payments.AccountGiftRevenue, Amount: -release}); err != nil {
				return err
			}
		}
		// The creator's share, on hold.
		t, err := q.LockCreatorTotals(ctx, creator)
		if err != nil {
			return err
		}
		diamonds := t.Diamonds + total
		held := creatorShare(diamonds)
		if err := payments.PostTx(ctx, tx, "gift_earnings", send.ID, sender, EarningsCurrency,
			payments.Leg{Code: payments.AccountGiftCreatorShare, Amount: held - t.HeldMinor},
			payments.Leg{Code: payments.AccountEarningsHold, Owner: creator, Amount: -(held - t.HeldMinor)}); err != nil {
			return err
		}
		if err := q.UpdateCreatorHeld(ctx, store.UpdateCreatorHeldParams{CreatorID: creator, Diamonds: diamonds, HeldMinor: held}); err != nil {
			return err
		}
		if err := q.InsertTransaction(ctx, store.InsertTransactionParams{ID: uuid.New(), UserID: sender, Kind: KindGiftSent, Coins: -total, Reference: send.ID}); err != nil {
			return err
		}
		out = toGiftSend(send)
		out.Balance = bal - total
		if also != nil {
			return also(tx, send)
		}
		return nil
	})
	if err != nil {
		return GiftSend{}, err
	}
	return out, nil
}

func ptrID(n uuid.NullUUID) *uuid.UUID {
	if !n.Valid {
		return nil
	}
	return &n.UUID
}

func toGiftSend(r store.CoinsGiftSend) GiftSend {
	return GiftSend{ID: r.ID, SenderID: r.SenderID, CreatorID: r.CreatorID, StreamID: ptrID(r.StreamID), VideoID: ptrID(r.VideoID), CommentID: ptrID(r.CommentID), GiftID: r.GiftID, Count: int(r.Count),
		Coins: r.Coins, CreatedAt: r.CreatedAt, ReleaseAt: r.ReleaseAt}
}

func (s *service) Earnings(ctx context.Context) (Earnings, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return Earnings{}, err
	}
	out := Earnings{Currency: EarningsCurrency}
	t, err := s.q.GetCreatorTotals(ctx, p.UserID)
	if err == nil {
		out.Gifts, out.Diamonds, out.OnHold, out.Released = t.Gifts, t.Diamonds, t.HeldMinor-t.ReleasedMinor, t.ReleasedMinor
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return Earnings{}, err
	}
	bal, err := payments.BalanceOf(ctx, s.pool, payments.AccountPayeeLiability, p.UserID, EarningsCurrency)
	if err != nil {
		return Earnings{}, err
	}
	out.Available = -bal
	return out, nil
}

func (s *service) GiftsReceived(ctx context.Context, after *httpx.Cursor, limit int) (httpx.Page[GiftSend], error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return httpx.Page[GiftSend]{}, err
	}
	arg := store.ListGiftsReceivedParams{CreatorID: p.UserID, RowLimit: httpx.RowLimit(limit)}
	if after != nil {
		arg.AfterAt, arg.AfterID = &after.At, uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.q.ListGiftsReceived(ctx, arg)
	if err != nil {
		return httpx.Page[GiftSend]{}, err
	}
	items := make([]GiftSend, len(rows))
	for i, r := range rows {
		items[i] = toGiftSend(r)
	}
	return httpx.BuildPage(items, limit, func(g GiftSend) httpx.Cursor { return httpx.Cursor{At: g.CreatedAt, ID: g.ID} }), nil
}

// ReleaseEarnings moves creators' gift earnings whose hold has ended into
// their payee balance (ADR 0035). core-api runs it from its hourly job; it
// returns how many creators it paid in.
func ReleaseEarnings(ctx context.Context, pool *pgxpool.Pool, now time.Time) (int, error) {
	q := store.New(pool)
	creators, err := q.DueCreators(ctx, store.DueCreatorsParams{Now: now, RowLimit: 500})
	if err != nil {
		return 0, err
	}
	n := 0
	for _, c := range creators {
		err := db.InTx(ctx, pool, func(tx pgx.Tx) error {
			qt := q.WithTx(tx)
			t, err := qt.LockCreatorTotals(ctx, c)
			if err != nil {
				return err
			}
			due, err := qt.ReleaseDueGifts(ctx, store.ReleaseDueGiftsParams{CreatorID: c, Now: &now})
			if err != nil || due.Diamonds == 0 {
				return err
			}
			released := t.ReleasedDiamonds + due.Diamonds
			minor := creatorShare(released)
			if err := payments.PostTx(ctx, tx, "gift_earnings_released", c, SystemActor, EarningsCurrency,
				payments.Leg{Code: payments.AccountEarningsHold, Owner: c, Amount: minor - t.ReleasedMinor},
				payments.Leg{Code: payments.AccountPayeeLiability, Owner: c, Amount: -(minor - t.ReleasedMinor)}); err != nil {
				return err
			}
			return qt.UpdateCreatorReleased(ctx, store.UpdateCreatorReleasedParams{CreatorID: c, ReleasedDiamonds: released, ReleasedMinor: minor})
		})
		if err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
