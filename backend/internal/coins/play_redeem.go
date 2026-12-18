package coins

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/benjipro-bayou/loop-media/backend/internal/coins/store"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// PlayCurrency is the price list Play packs are taken from. Google charges
// the buyer in their own currency; Loop books the pack at its USD price.
const PlayCurrency = "USD"

// PlayVoidedWindow is how far back each voided purchases sync reads.
const PlayVoidedWindow = 7 * 24 * time.Hour

// WithPlay turns on Google Play Billing redemption (ADR 0051).
func WithPlay(api PlayAPI) Option { return func(sv *service) { sv.play = api } }

// PlayProductID is the Play product id of a pack with this many coins.
func PlayProductID(coins int64) string { return PlayProductPrefix + strconv.FormatInt(coins, 10) }

func playProductCoins(product string) (int64, bool) {
	n, ok := strings.CutPrefix(product, PlayProductPrefix)
	if !ok {
		return 0, false
	}
	c, err := strconv.ParseInt(n, 10, 64)
	if err != nil || c < 1 || c > MaxPackCoins || PlayProductID(c) != product {
		return 0, false
	}
	return c, true
}

func playUnavailable() error {
	return httpx.Unavailable("payment-provider", "Google Play unavailable", "Google Play did not answer; the app will try again")
}

func (s *service) RedeemPlayPurchase(ctx context.Context, product, token string) (Purchase, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return Purchase{}, err
	}
	if s.play == nil {
		return Purchase{}, httpx.Unprocessable("coins-unavailable", "Google Play purchases are off", "this server does not take Google Play purchases")
	}
	coins, ok := playProductCoins(product)
	if !ok || !playTokenRE.MatchString(token) {
		return Purchase{}, httpx.Unprocessable("play-purchase-invalid", "Not a coin purchase", "the product or purchase token is not valid")
	}
	// A purchase already redeemed (the app retrying after a lost answer)
	// only needs consuming again.
	if row, err := s.q.GetPurchaseByRef(ctx, store.GetPurchaseByRefParams{Provider: PlayProvider, ProviderRef: &token}); err == nil {
		if row.UserID != p.UserID {
			return Purchase{}, httpx.Forbidden("this purchase belongs to another account")
		}
		return s.finishPlay(ctx, product, token, row)
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return Purchase{}, err
	}
	if age, ok := p.Age(s.now()); !ok || age < MinBuyerAge {
		// Not consumed: Google refunds a purchase nobody acknowledges.
		return Purchase{}, httpx.Unprocessable("coins-age", "Coins are for adults", "you must be 18 or older, with a birth date on your account, to buy coins")
	}
	pack, err := s.q.ActivePackByCoins(ctx, store.ActivePackByCoinsParams{Coins: coins, Currency: PlayCurrency})
	if errors.Is(err, pgx.ErrNoRows) {
		return Purchase{}, httpx.Unprocessable("coin-pack-retired", "Pack no longer on sale", "no coin pack on the price list matches this Play product")
	} else if err != nil {
		return Purchase{}, err
	}
	gp, err := s.play.Get(ctx, product, token)
	var he *PlayHTTPError
	if errors.As(err, &he) && (he.Status == 400 || he.Status == 404 || he.Status == 410) {
		return Purchase{}, httpx.Unprocessable("play-purchase-invalid", "Purchase not found", "Google Play does not know this purchase")
	} else if err != nil {
		slog.ErrorContext(ctx, "coins: play purchase lookup failed", "err", err)
		return Purchase{}, playUnavailable()
	}
	switch {
	case gp.AccountID != PlayAccountID(p.UserID):
		return Purchase{}, httpx.Forbidden("this purchase was made for another account")
	case gp.PurchaseState == 2:
		return Purchase{}, httpx.Conflict("Google Play is still waiting for the payment; coins arrive when it clears")
	case gp.PurchaseState != 0:
		return Purchase{}, httpx.Unprocessable("play-purchase-cancelled", "Purchase cancelled", "Google Play cancelled this purchase")
	case gp.ConsumptionState == 1:
		// Consumed but unknown to Loop: never credit it twice.
		return Purchase{}, httpx.Unprocessable("play-purchase-used", "Purchase already used", "this purchase was already redeemed")
	}
	if err := s.checkLimit(ctx, p.UserID, pack.Coins); err != nil {
		return Purchase{}, err
	}
	row, err := s.q.InsertPurchase(ctx, store.InsertPurchaseParams{ID: uuid.New(), UserID: p.UserID, PackID: pack.ID, Coins: pack.Coins,
		Currency: pack.Currency, PriceMinor: pack.PriceMinor, Provider: PlayProvider})
	if err != nil {
		return Purchase{}, err
	}
	if _, err := s.q.SetPurchaseCheckout(ctx, store.SetPurchaseCheckoutParams{ID: row.ID, ProviderRef: &token}); err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23505" { // a parallel redeem of the same token won
			reason := "duplicate"
			_, _ = s.q.FailPurchase(ctx, store.FailPurchaseParams{ID: row.ID, FailureReason: &reason})
			return Purchase{}, httpx.Conflict("this purchase is being redeemed; try again")
		}
		return Purchase{}, err
	}
	ev := ProviderEvent{ID: PlayProvider + ":" + gp.OrderID, Type: EventCheckoutCompleted, Ref: token, Currency: pack.Currency, AmountMinor: pack.PriceMinor}
	if gp.OrderID == "" {
		ev.ID = PlayProvider + ":" + token
	}
	if err := s.handlePurchaseEvent(ctx, PlayProvider, ev); err != nil {
		return Purchase{}, err
	}
	row, err = s.q.GetPurchase(ctx, row.ID)
	if err != nil {
		return Purchase{}, err
	}
	return s.finishPlay(ctx, product, token, row)
}

// finishPlay consumes a credited purchase so the pack can be bought again.
// If Google does not answer, the app retries; the coins are already in.
func (s *service) finishPlay(ctx context.Context, product, token string, row store.CoinsPurchase) (Purchase, error) {
	if row.Status == StatusCompleted {
		if err := s.play.Consume(ctx, product, token); err != nil {
			slog.ErrorContext(ctx, "coins: play consume failed", "purchase", row.ID, "err", err)
			return Purchase{}, playUnavailable()
		}
	}
	return toPurchase(row), nil
}

func (s *service) SyncPlayVoided(ctx context.Context) (int, error) {
	if s.play == nil {
		return 0, nil
	}
	voided, err := s.play.Voided(ctx, s.now().Add(-PlayVoidedWindow))
	if err != nil {
		return 0, err
	}
	n := 0
	for _, v := range voided {
		if !playTokenRE.MatchString(v.Token) {
			continue
		}
		row, err := s.q.GetPurchaseByRef(ctx, store.GetPurchaseByRefParams{Provider: PlayProvider, ProviderRef: &v.Token})
		if errors.Is(err, pgx.ErrNoRows) {
			continue // never redeemed on Loop
		} else if err != nil {
			return n, err
		}
		if row.Status != StatusCompleted {
			continue
		}
		typ, reason := EventChargeRefunded, "play_refund"
		if v.Reason == 7 {
			typ, reason = EventChargeDisputed, "play_chargeback"
		}
		ev := ProviderEvent{ID: PlayProvider + ":void:" + v.Token, Type: typ, Ref: v.Token,
			Currency: strings.TrimSpace(row.Currency), AmountMinor: row.PriceMinor, Reason: reason}
		if err := s.handlePurchaseEvent(ctx, PlayProvider, ev); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
