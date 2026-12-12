package coins

import (
	"context"
	"errors"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benjipro-bayou/loop-media/backend/internal/coins/store"
	"github.com/benjipro-bayou/loop-media/backend/internal/payments"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// Statuses of a purchase the provider reversed (ADR 0036).
const (
	StatusRefunded    = "refunded"
	StatusChargedBack = "charged_back"
)

// Wallet history kinds added by refunds (ADR 0036).
const (
	KindChargeback   = "chargeback"
	KindGiftReversed = "gift_reversed"
)

// New-account purchase limit defaults (ADR 0036): accounts younger than
// 30 days may buy at most 7,000 coins (about 100 USD) per 24 hours.
const (
	DefaultNewAccountAge   = 30 * 24 * time.Hour
	DefaultNewAccountCoins = 7000
)

// AccountCreated returns when a user's account was created.
type AccountCreated func(ctx context.Context, user uuid.UUID) (time.Time, error)

type purchaseLimit struct {
	maxAge  time.Duration
	coins   int64
	created AccountCreated
}

// WithNewAccountLimit caps the coins a new account may buy per 24 hours.
// maxAge 0 turns the limit off.
func WithNewAccountLimit(maxAge time.Duration, coins int64, created AccountCreated) Option {
	return func(sv *service) {
		if maxAge > 0 && created != nil {
			sv.limit = &purchaseLimit{maxAge: maxAge, coins: coins, created: created}
		}
	}
}

// checkLimit refuses a purchase over the new-account daily limit.
func (s *service) checkLimit(ctx context.Context, user uuid.UUID, coins int64) error {
	if s.limit == nil {
		return nil
	}
	now := s.now()
	created, err := s.limit.created(ctx, user)
	if errors.Is(err, pgx.ErrNoRows) {
		created = now // no profile yet: a brand-new account
	} else if err != nil {
		return err
	}
	if now.Sub(created) >= s.limit.maxAge {
		return nil
	}
	bought, err := s.q.CoinsBoughtSince(ctx, store.CoinsBoughtSinceParams{UserID: user, Since: now.Add(-24 * time.Hour)})
	if err != nil {
		return err
	}
	if bought+coins > s.limit.coins {
		return httpx.Unprocessable("coins-daily-limit", "Daily coin limit reached",
			"new accounts can buy a limited number of coins each day; try a smaller pack or come back tomorrow")
	}
	return nil
}

// paidCoinsTx posts a completed purchase. Coins first pay off a negative
// wallet left by an earlier refund; the money for those coins is revenue
// again, the rest is held as unspent-coin liability.
func paidCoinsTx(ctx context.Context, tx pgx.Tx, pur store.CoinsPurchase) error {
	bal, err := walletBalance(ctx, tx, pur.UserID)
	if err != nil {
		return err
	}
	cur := strings.TrimSpace(pur.Currency)
	var revenue int64
	if bal < 0 {
		owed := min(-bal, pur.Coins)
		revenue = mulDiv(pur.PriceMinor, owed, pur.Coins)
	}
	if err := payments.PostTx(ctx, tx, "coin_purchase", pur.ID, SystemActor, payments.CoinCurrency,
		payments.Leg{Code: payments.AccountCoinIssue, Amount: pur.Coins},
		payments.Leg{Code: payments.AccountCoinWallet, Owner: pur.UserID, Amount: -pur.Coins}); err != nil {
		return err
	}
	return payments.PostTx(ctx, tx, "coin_purchase", pur.ID, SystemActor, cur,
		payments.Leg{Code: payments.AccountProviderClearing, Amount: pur.PriceMinor},
		payments.Leg{Code: payments.AccountCoinLiability, Owner: pur.UserID, Amount: -(pur.PriceMinor - revenue)},
		payments.Leg{Code: payments.AccountGiftRevenue, Amount: -revenue})
}

// reverseTx applies a refund or chargeback to a completed purchase:
//
//  1. coins still in the wallet are taken back first;
//  2. if the buyer already spent them, gifts they sent whose creator
//     earnings are still on hold are clawed back, newest first;
//  3. whatever is left becomes a negative wallet: no gifts until the next
//     purchase pays it off.
//
// The money goes back out of provider clearing: from the buyer's
// unspent-coin liability for the coins still held, and as a reversal of
// gift revenue for the coins already spent.
func (s *service) reverseTx(ctx context.Context, tx pgx.Tx, q *store.Queries, pur store.CoinsPurchase, status, reason string) error {
	row, err := q.ReversePurchase(ctx, store.ReversePurchaseParams{ID: pur.ID, Status: status, Reason: &reason})
	if err != nil {
		return err
	}
	cur := strings.TrimSpace(row.Currency)
	bal, err := walletBalance(ctx, tx, row.UserID)
	if err != nil {
		return err
	}
	held := max(bal, 0)
	fromWallet := min(row.Coins, held)

	// Money back from the liability that backs the coins still held.
	liab, err := payments.OwnerBalancesTx(ctx, tx, payments.AccountCoinLiability, row.UserID)
	if err != nil {
		return err
	}
	var fromLiability int64
	if unspent := -liab[cur]; unspent > 0 && fromWallet > 0 {
		fromLiability = min(mulDiv(unspent, fromWallet, held), row.PriceMinor)
		if fromWallet == held {
			fromLiability = min(unspent, row.PriceMinor)
		}
	}
	if err := payments.PostTx(ctx, tx, status, row.ID, SystemActor, cur,
		payments.Leg{Code: payments.AccountProviderClearing, Amount: -row.PriceMinor},
		payments.Leg{Code: payments.AccountCoinLiability, Owner: row.UserID, Amount: fromLiability},
		payments.Leg{Code: payments.AccountGiftRevenue, Amount: row.PriceMinor - fromLiability}); err != nil {
		return err
	}

	// Claw back gifts still on hold for the coins already spent.
	short := row.Coins - fromWallet
	if short > 0 {
		clawed, err := s.clawBackTx(ctx, tx, q, row.UserID, short)
		if err != nil {
			return err
		}
		short -= clawed
	}

	// Take the purchase's coins out of the wallet.
	if err := payments.PostTx(ctx, tx, status, row.ID, SystemActor, payments.CoinCurrency,
		payments.Leg{Code: payments.AccountCoinWallet, Owner: row.UserID, Amount: row.Coins},
		payments.Leg{Code: payments.AccountCoinIssue, Amount: -row.Coins}); err != nil {
		return err
	}
	kind := KindRefund
	if status == StatusChargedBack {
		kind = KindChargeback
	}
	if err := q.InsertTransaction(ctx, store.InsertTransactionParams{ID: uuid.New(), UserID: row.UserID, Kind: kind, Coins: -row.Coins, Reference: row.ID}); err != nil {
		return err
	}
	if short > 0 {
		slog.WarnContext(ctx, "coins: reversed purchase leaves a negative wallet", "purchase", row.ID, "user", row.UserID, "coins_owed", short, "status", status)
	}
	return nil
}

// clawBackTx takes up to coins back from gifts the sender sent whose
// creator earnings are still on hold. It returns the coins taken back,
// which go back into the sender's wallet.
func (s *service) clawBackTx(ctx context.Context, tx pgx.Tx, q *store.Queries, sender uuid.UUID, coins int64) (int64, error) {
	gifts, err := q.HeldGiftsBySender(ctx, sender)
	if err != nil {
		return 0, err
	}
	// Take what each gift gives, then lock creators in a fixed order (the
	// same order as ReleaseEarnings: creator totals, then gift rows).
	take := map[uuid.UUID]int64{}
	byCreator := map[uuid.UUID][]store.HeldGiftsBySenderRow{}
	left := coins
	for _, g := range gifts {
		if left == 0 {
			break
		}
		x := min(g.Remaining, left)
		take[g.ID] = x
		byCreator[g.CreatorID] = append(byCreator[g.CreatorID], g)
		left -= x
	}
	creators := make([]uuid.UUID, 0, len(byCreator))
	for c := range byCreator {
		creators = append(creators, c)
	}
	sort.Slice(creators, func(i, j int) bool { return creators[i].String() < creators[j].String() })
	var total int64
	for _, c := range creators {
		t, err := q.LockCreatorTotals(ctx, c)
		if err != nil {
			return total, err
		}
		var diamonds int64
		for _, g := range byCreator[c] {
			n, err := q.ReverseGiftCoins(ctx, store.ReverseGiftCoinsParams{ID: g.ID, Coins: take[g.ID]})
			if err != nil {
				return total, err
			}
			if n == 0 {
				continue // released meanwhile: the creator keeps it
			}
			diamonds += take[g.ID]
			if err := payments.PostTx(ctx, tx, "gift_reversed", g.ID, SystemActor, payments.CoinCurrency,
				payments.Leg{Code: payments.AccountCoinSpent, Amount: take[g.ID]},
				payments.Leg{Code: payments.AccountCoinWallet, Owner: sender, Amount: -take[g.ID]}); err != nil {
				return total, err
			}
			if err := q.InsertTransaction(ctx, store.InsertTransactionParams{ID: uuid.New(), UserID: sender, Kind: KindGiftReversed, Coins: take[g.ID], Reference: g.ID}); err != nil {
				return total, err
			}
		}
		if diamonds == 0 {
			continue
		}
		left := t.Diamonds - diamonds
		heldMinor := creatorShare(left)
		if err := payments.PostTx(ctx, tx, "gift_earnings_reversed", c, SystemActor, EarningsCurrency,
			payments.Leg{Code: payments.AccountEarningsHold, Owner: c, Amount: t.HeldMinor - heldMinor},
			payments.Leg{Code: payments.AccountGiftCreatorShare, Amount: -(t.HeldMinor - heldMinor)}); err != nil {
			return total, err
		}
		if err := q.SetCreatorHeld(ctx, store.SetCreatorHeldParams{CreatorID: c, Diamonds: left, HeldMinor: heldMinor}); err != nil {
			return total, err
		}
		total += diamonds
	}
	return total, nil
}
