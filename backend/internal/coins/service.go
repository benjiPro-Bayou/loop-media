// Package coins owns Loop coins (ADR 0034): the coin pack price list, coin
// purchases through a payment provider's hosted checkout, and each user's
// wallet. Balances and the money paid for coins are entries on the
// payments ledger (coins in ledger currency XLC), so a wallet can never
// move without a balanced journal entry. Authorization is checked here.
package coins

import (
	"context"
	"errors"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/audit"
	"github.com/benjipro-bayou/loop-media/backend/internal/coins/store"
	"github.com/benjipro-bayou/loop-media/backend/internal/payments"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/db"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// MinBuyerAge is the youngest age that may buy coins (ADR 0034).
const MinBuyerAge = 18

// MaxPackCoins is the largest pack finance can price.
const MaxPackCoins = 1_000_000

// Purchase statuses.
const (
	StatusPending   = "pending"
	StatusCompleted = "completed"
	StatusFailed    = "failed"
)

// Transaction kinds a wallet history shows.
const (
	KindPurchase   = "purchase"
	KindGiftSent   = "gift_sent"
	KindRefund     = "refund"
	KindAdjustment = "adjustment"
)

// Pack is one entry of the coin price list.
type Pack struct {
	ID         uuid.UUID
	Coins      int64
	Currency   string
	PriceMinor int64
	Active     bool
	CreatedAt  time.Time
}

// Purchase is a user buying one pack.
type Purchase struct {
	ID          uuid.UUID
	UserID      uuid.UUID
	PackID      uuid.UUID
	Coins       int64
	Currency    string
	PriceMinor  int64
	Provider    string
	Status      string
	CheckoutURL string
	// FailureReason is the provider's reason for a failed payment.
	FailureReason string
	CreatedAt     time.Time
	CompletedAt   *time.Time
}

// Wallet is a user's coins.
type Wallet struct {
	Coins int64
}

// Transaction is one line of a wallet's history.
type Transaction struct {
	ID        uuid.UUID
	Kind      string
	Coins     int64 // signed: received positive, spent negative
	Reference uuid.UUID
	CreatedAt time.Time
}

// CurrencySales is coin sales in one currency.
type CurrencySales struct {
	Currency  string
	Purchases int64
	CoinsSold int64
	Gross     int64
	// Unspent is money paid for coins users still hold (deferred revenue).
	Unspent int64
}

// Summary is the finance view of coins (design screen F6).
type Summary struct {
	Currencies []CurrencySales
	// CoinsOutstanding is coins held in all wallets.
	CoinsOutstanding int64
	// Wallets is the number of wallets that ever held coins.
	Wallets int64
}

// Service is the coins module's public interface.
type Service interface {
	// Packs lists the active price list, optionally for one currency.
	Packs(ctx context.Context, currency string) ([]Pack, error)
	// CreatePack adds a pack to the price list. Finance with step-up MFA.
	CreatePack(ctx context.Context, coins int64, currency string, priceMinor int64) (Pack, error)
	// RetirePack takes a pack off the price list. Finance with step-up MFA.
	RetirePack(ctx context.Context, id uuid.UUID) (Pack, error)
	// Wallet is the caller's coin balance.
	Wallet(ctx context.Context) (Wallet, error)
	// Transactions is the caller's wallet history, newest first.
	Transactions(ctx context.Context, after *httpx.Cursor, limit int) (httpx.Page[Transaction], error)
	// StartPurchase starts buying a pack: 18+ only. Returns the
	// provider's checkout page.
	StartPurchase(ctx context.Context, packID uuid.UUID) (Purchase, error)
	// Purchase is one of the caller's purchases.
	Purchase(ctx context.Context, id uuid.UUID) (Purchase, error)
	// Summary is coins sold and unspent per currency. Finance with step-up MFA.
	Summary(ctx context.Context) (Summary, error)
	// HandleProviderEvent applies a verified provider webhook. Replays and
	// events for purchases no longer pending change nothing.
	HandleProviderEvent(ctx context.Context, provider string, e ProviderEvent) error
}

type service struct {
	pool     *pgxpool.Pool
	q        *store.Queries
	stepUp   authz.StepUpPolicy
	provider Provider
	now      func() time.Time
}

// New returns the coins service. provider takes every new purchase.
func New(pool *pgxpool.Pool, stepUp authz.StepUpPolicy, provider Provider) Service {
	return &service{pool: pool, q: store.New(pool), stepUp: stepUp, provider: provider, now: time.Now}
}

var currencyCode = regexp.MustCompile(`^[A-Z]{3}$`)

// SystemActor records ledger entries made by provider webhooks.
var SystemActor = uuid.Nil

func toPack(p store.CoinsPack) Pack {
	return Pack{ID: p.ID, Coins: p.Coins, Currency: p.Currency, PriceMinor: p.PriceMinor, Active: p.Active, CreatedAt: p.CreatedAt}
}

func toPurchase(p store.CoinsPurchase) Purchase {
	out := Purchase{ID: p.ID, UserID: p.UserID, PackID: p.PackID, Coins: p.Coins, Currency: p.Currency, PriceMinor: p.PriceMinor,
		Provider: p.Provider, Status: p.Status, CreatedAt: p.CreatedAt, CompletedAt: p.CompletedAt}
	if p.CheckoutUrl != nil {
		out.CheckoutURL = *p.CheckoutUrl
	}
	if p.FailureReason != nil {
		out.FailureReason = *p.FailureReason
	}
	return out
}

func (s *service) authorizeFinance(ctx context.Context) (authz.Principal, error) {
	p, err := authz.RequireRole(ctx, authz.RoleFinance)
	if err != nil {
		return p, err
	}
	return p, s.stepUp.Check(p)
}

func (s *service) Packs(ctx context.Context, currency string) ([]Pack, error) {
	if _, err := authz.FromContext(ctx); err != nil {
		return nil, err
	}
	var cur *string
	if currency != "" {
		if !currencyCode.MatchString(currency) {
			return nil, httpx.Validation("", httpx.FieldError{Field: "currency", Message: "must be an ISO 4217 code"})
		}
		cur = &currency
	}
	rows, err := s.q.ListActivePacks(ctx, cur)
	if err != nil {
		return nil, err
	}
	out := make([]Pack, len(rows))
	for i, r := range rows {
		out[i] = toPack(r)
	}
	return out, nil
}

func (s *service) CreatePack(ctx context.Context, coins int64, currency string, priceMinor int64) (Pack, error) {
	p, err := s.authorizeFinance(ctx)
	if err != nil {
		return Pack{}, err
	}
	var fields []httpx.FieldError
	if coins < 1 || coins > MaxPackCoins {
		fields = append(fields, httpx.FieldError{Field: "coins", Message: "must be 1 to 1000000"})
	}
	if !currencyCode.MatchString(currency) || currency == payments.CoinCurrency {
		fields = append(fields, httpx.FieldError{Field: "price.currency", Message: "must be an ISO 4217 code"})
	}
	if priceMinor < 1 {
		fields = append(fields, httpx.FieldError{Field: "price.minor_units", Message: "must be at least 1"})
	}
	if len(fields) > 0 {
		return Pack{}, httpx.Validation("", fields...)
	}
	var out Pack
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		row, err := s.q.WithTx(tx).InsertPack(ctx, store.InsertPackParams{ID: uuid.New(), Coins: coins, Currency: currency, PriceMinor: priceMinor,
			CreatedBy: uuid.NullUUID{UUID: p.UserID, Valid: true}})
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return httpx.Conflict("an active pack with this many coins exists in this currency; retire it first")
		} else if err != nil {
			return err
		}
		out = toPack(row)
		return audit.Record(ctx, tx, audit.Entry{ActorID: p.UserID, Action: "coin_pack.created", SubjectType: "coin_pack", SubjectID: row.ID,
			Details: map[string]any{"coins": coins, "currency": currency, "price_minor": priceMinor}})
	})
	return out, err
}

func (s *service) RetirePack(ctx context.Context, id uuid.UUID) (Pack, error) {
	p, err := s.authorizeFinance(ctx)
	if err != nil {
		return Pack{}, err
	}
	var out Pack
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		row, err := q.RetirePack(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			cur, err := q.GetPack(ctx, id)
			if errors.Is(err, pgx.ErrNoRows) {
				return httpx.NotFound("")
			} else if err != nil {
				return err
			}
			out = toPack(cur) // already retired: nothing to do
			return nil
		} else if err != nil {
			return err
		}
		out = toPack(row)
		return audit.Record(ctx, tx, audit.Entry{ActorID: p.UserID, Action: "coin_pack.retired", SubjectType: "coin_pack", SubjectID: row.ID,
			Details: map[string]any{"coins": row.Coins, "currency": row.Currency, "price_minor": row.PriceMinor}})
	})
	return out, err
}

// walletBalance is the user's coins (the wallet account is a credit).
func walletBalance(ctx context.Context, tx pgx.Tx, user uuid.UUID) (int64, error) {
	b, err := payments.BalanceTx(ctx, tx, payments.AccountCoinWallet, user, payments.CoinCurrency)
	return -b, err
}

func (s *service) Wallet(ctx context.Context) (Wallet, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return Wallet{}, err
	}
	var w Wallet
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		w.Coins, err = walletBalance(ctx, tx, p.UserID)
		return err
	})
	return w, err
}

func (s *service) Transactions(ctx context.Context, after *httpx.Cursor, limit int) (httpx.Page[Transaction], error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return httpx.Page[Transaction]{}, err
	}
	arg := store.ListTransactionsParams{UserID: p.UserID, RowLimit: httpx.RowLimit(limit)}
	if after != nil {
		arg.AfterAt, arg.AfterID = &after.At, uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.q.ListTransactions(ctx, arg)
	if err != nil {
		return httpx.Page[Transaction]{}, err
	}
	items := make([]Transaction, len(rows))
	for i, r := range rows {
		items[i] = Transaction{ID: r.ID, Kind: r.Kind, Coins: r.Coins, Reference: r.Reference, CreatedAt: r.CreatedAt}
	}
	return httpx.BuildPage(items, limit, func(t Transaction) httpx.Cursor { return httpx.Cursor{At: t.CreatedAt, ID: t.ID} }), nil
}

func (s *service) StartPurchase(ctx context.Context, packID uuid.UUID) (Purchase, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return Purchase{}, err
	}
	if age, ok := p.Age(s.now()); !ok || age < MinBuyerAge {
		return Purchase{}, httpx.Unprocessable("coins-age", "Coins are for adults", "you must be 18 or older, with a birth date on your account, to buy coins")
	}
	if s.provider == nil {
		return Purchase{}, httpx.Unprocessable("coins-unavailable", "Coins are not on sale", "this server has no payment provider configured")
	}
	pack, err := s.q.GetPack(ctx, packID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Purchase{}, httpx.NotFound("")
	} else if err != nil {
		return Purchase{}, err
	}
	if !pack.Active {
		return Purchase{}, httpx.Unprocessable("coin-pack-retired", "Pack no longer on sale", "this coin pack was taken off the price list")
	}
	row, err := s.q.InsertPurchase(ctx, store.InsertPurchaseParams{ID: uuid.New(), UserID: p.UserID, PackID: pack.ID, Coins: pack.Coins,
		Currency: pack.Currency, PriceMinor: pack.PriceMinor, Provider: s.provider.Name()})
	if err != nil {
		return Purchase{}, err
	}
	sess, err := s.provider.CreateCheckout(ctx, Checkout{PurchaseID: row.ID, UserID: p.UserID, Coins: row.Coins, Currency: row.Currency, AmountMinor: row.PriceMinor})
	if err != nil {
		slog.ErrorContext(ctx, "coins: checkout failed", "provider", s.provider.Name(), "purchase", row.ID, "err", err)
		reason := "checkout_failed"
		_, _ = s.q.FailPurchase(ctx, store.FailPurchaseParams{ID: row.ID, FailureReason: &reason})
		return Purchase{}, httpx.Unavailable("payment-provider", "Payment provider unavailable", "the payment provider did not answer; try again")
	}
	var checkoutURL *string
	if sess.URL != "" {
		checkoutURL = &sess.URL
	}
	row, err = s.q.SetPurchaseCheckout(ctx, store.SetPurchaseCheckoutParams{ID: row.ID, ProviderRef: &sess.Ref, CheckoutUrl: checkoutURL})
	if err != nil {
		return Purchase{}, err
	}
	return toPurchase(row), nil
}

func (s *service) Purchase(ctx context.Context, id uuid.UUID) (Purchase, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return Purchase{}, err
	}
	row, err := s.q.GetPurchase(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && row.UserID != p.UserID) {
		return Purchase{}, httpx.NotFound("")
	} else if err != nil {
		return Purchase{}, err
	}
	return toPurchase(row), nil
}

func (s *service) Summary(ctx context.Context) (Summary, error) {
	if _, err := s.authorizeFinance(ctx); err != nil {
		return Summary{}, err
	}
	sales, err := s.q.SalesByCurrency(ctx)
	if err != nil {
		return Summary{}, err
	}
	bal, err := payments.BalancesByCode(ctx, s.pool, payments.AccountCoinLiability, payments.AccountCoinWallet)
	if err != nil {
		return Summary{}, err
	}
	out := Summary{Currencies: []CurrencySales{}}
	unspent := map[string]int64{}
	for _, b := range bal {
		switch {
		case b.Code == payments.AccountCoinWallet && b.Currency == payments.CoinCurrency:
			out.CoinsOutstanding, out.Wallets = -b.Balance, b.Owners
		case b.Code == payments.AccountCoinLiability:
			unspent[b.Currency] = -b.Balance
		}
	}
	for _, r := range sales {
		c := strings.TrimSpace(r.Currency)
		out.Currencies = append(out.Currencies, CurrencySales{Currency: c, Purchases: r.Purchases, CoinsSold: r.Coins, Gross: r.GrossMinor, Unspent: unspent[c]})
	}
	return out, nil
}

func (s *service) HandleProviderEvent(ctx context.Context, provider string, e ProviderEvent) error {
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		n, err := q.InsertProviderEvent(ctx, store.InsertProviderEventParams{Provider: provider, EventID: e.ID})
		if err != nil || n == 0 {
			return err // n == 0: a replay
		}
		pur, err := q.GetPurchaseByRefForUpdate(ctx, store.GetPurchaseByRefForUpdateParams{Provider: provider, ProviderRef: &e.Ref})
		if errors.Is(err, pgx.ErrNoRows) {
			slog.WarnContext(ctx, "coins: webhook for an unknown checkout", "provider", provider, "ref", e.Ref)
			return nil
		} else if err != nil {
			return err
		}
		if pur.Status != StatusPending {
			return nil
		}
		if e.Type == EventCheckoutFailed {
			reason := e.Reason
			if reason == "" {
				reason = "payment_failed"
			}
			_, err := q.FailPurchase(ctx, store.FailPurchaseParams{ID: pur.ID, FailureReason: &reason})
			return err
		}
		if e.Currency != strings.TrimSpace(pur.Currency) || e.AmountMinor != pur.PriceMinor {
			// Never credit coins for a different amount than the price list.
			slog.ErrorContext(ctx, "coins: paid amount does not match the purchase", "purchase", pur.ID,
				"paid_currency", e.Currency, "paid_minor", e.AmountMinor)
			reason := "amount_mismatch"
			_, err := q.FailPurchase(ctx, store.FailPurchaseParams{ID: pur.ID, FailureReason: &reason})
			return err
		}
		if _, err := q.CompletePurchase(ctx, pur.ID); err != nil {
			return err
		}
		if err := q.InsertTransaction(ctx, store.InsertTransactionParams{ID: uuid.New(), UserID: pur.UserID, Kind: KindPurchase, Coins: pur.Coins, Reference: pur.ID}); err != nil {
			return err
		}
		if err := payments.PostTx(ctx, tx, "coin_purchase", pur.ID, SystemActor, payments.CoinCurrency,
			payments.Leg{Code: payments.AccountCoinIssue, Amount: pur.Coins},
			payments.Leg{Code: payments.AccountCoinWallet, Owner: pur.UserID, Amount: -pur.Coins}); err != nil {
			return err
		}
		return payments.PostTx(ctx, tx, "coin_purchase", pur.ID, SystemActor, strings.TrimSpace(pur.Currency),
			payments.Leg{Code: payments.AccountProviderClearing, Amount: pur.PriceMinor},
			payments.Leg{Code: payments.AccountCoinLiability, Owner: pur.UserID, Amount: -pur.PriceMinor})
	})
}
