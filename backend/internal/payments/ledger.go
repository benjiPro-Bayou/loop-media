package payments

import (
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benjipro-bayou/loop-media/backend/internal/payments/store"
)

// Ledger accounts other modules post to (ads billing, ADR 0019). Signs as
// everywhere on the ledger: debit positive, credit negative.
const (
	// AccountAdvertiserBalance is money an advertiser has with Loop
	// (owner: the advertiser). Credit (negative) is prepaid money; a debit
	// balance is money the advertiser owes under its credit line.
	AccountAdvertiserBalance = "advertiser_balance"
	// AccountBankClearing is bank transfers received and not yet matched
	// to the bank statement.
	AccountBankClearing = "bank_clearing"
	// AccountAdReserve is a campaign's committed budget (owner: the campaign).
	AccountAdReserve = "ad_reserve"
	// AccountAdRevenue is recognised ad spend.
	AccountAdRevenue = "ad_revenue"

	// Coins (ADR 0034). Coins are posted in CoinCurrency; the money paid
	// for them in the price currency.

	// AccountCoinIssue is coins the platform issued (debit: coins sold).
	AccountCoinIssue = "coin_issue"
	// AccountCoinWallet is a user's coins (owner: the user). Credit
	// (negative) is coins the user holds.
	AccountCoinWallet = "coin_wallet"
	// AccountCoinLiability is money paid for coins not yet spent (owner:
	// the user), deferred revenue.
	AccountCoinLiability = "coin_liability"
	// AccountProviderClearing is money a payment provider collected and
	// has not yet settled to the bank.
	AccountProviderClearing = "provider_clearing"

	// LIVE gifts (ADR 0035).

	// AccountCoinSpent is coins spent on gifts (credit), the other side of
	// the sender's wallet.
	AccountCoinSpent = "coin_spent"
	// AccountGiftRevenue is money recognised when coins are spent.
	AccountGiftRevenue = "gift_revenue"
	// AccountGiftCreatorShare is the creators' share of gifts, an expense.
	AccountGiftCreatorShare = "gift_creator_share"
	// AccountEarningsHold is a creator's gift earnings during the hold
	// (owner: the creator); they then move to payee_liability.
	AccountEarningsHold = "earnings_hold"

	// Shop (ADR 0038, ADR 0039).

	// AccountShopEscrow is money buyers paid for a seller's orders that are
	// not yet complete (owner: the seller).
	AccountShopEscrow = "shop_escrow"
	// AccountShopCommission is Loop's commission on completed orders.
	AccountShopCommission = "shop_commission"
)

// CoinCurrency is the ledger code for Loop coins. X codes are left free
// by ISO 4217, so it never clashes with a real currency.
const CoinCurrency = "XLC"

// Leg is one side of a journal entry, by account code and owner
// (uuid.Nil: an account without owner).
type Leg struct {
	Code   string
	Owner  uuid.UUID
	Amount int64
}

func ensure(ctx context.Context, q *store.Queries, code string, owner uuid.UUID, currency string) (store.PaymentsAccount, error) {
	return q.EnsureAccount(ctx, store.EnsureAccountParams{ID: uuid.New(), Code: code, OwnerID: uuid.NullUUID{UUID: owner, Valid: owner != uuid.Nil}, Currency: currency})
}

// PostTx writes one journal entry inside the caller's transaction, creating
// accounts as needed. The database rejects it at commit unless it balances.
func PostTx(ctx context.Context, tx pgx.Tx, kind string, ref, by uuid.UUID, currency string, legs ...Leg) error {
	q := store.New(tx)
	resolved := make([]leg, 0, len(legs))
	for _, l := range legs {
		if l.Amount == 0 {
			continue
		}
		a, err := ensure(ctx, q, l.Code, l.Owner, currency)
		if err != nil {
			return err
		}
		resolved = append(resolved, leg{a.ID, l.Amount})
	}
	if len(resolved) == 0 {
		return nil
	}
	return post(ctx, q, kind, ref, by, currency, resolved...)
}

// BalanceTx locks an account inside the caller's transaction and returns
// its balance (0 for an account with no postings yet). Two transactions
// that both lock it before spending cannot overspend it.
func BalanceTx(ctx context.Context, tx pgx.Tx, code string, owner uuid.UUID, currency string) (int64, error) {
	q := store.New(tx)
	a, err := ensure(ctx, q, code, owner, currency)
	if err != nil {
		return 0, err
	}
	if _, err := q.LockAccount(ctx, a.ID); err != nil {
		return 0, err
	}
	return q.AccountBalance(ctx, a.ID)
}

// CodeBalance is the sum of every account with one code in one currency.
type CodeBalance struct {
	Code     string
	Currency string
	// Balance is signed: debit positive, credit negative.
	Balance int64
	// Owners counts the owners of these accounts.
	Owners int64
}

// BalancesByCode sums the ledger per account code and currency, for other
// modules' finance views.
func BalancesByCode(ctx context.Context, d store.DBTX, codes ...string) ([]CodeBalance, error) {
	rows, err := store.New(d).BalancesByCode(ctx)
	if err != nil {
		return nil, err
	}
	var out []CodeBalance
	for _, r := range rows {
		if len(codes) > 0 && !slices.Contains(codes, r.Code) {
			continue
		}
		out = append(out, CodeBalance{Code: r.Code, Currency: strings.TrimSpace(r.Currency), Balance: r.Balance, Owners: r.Owners})
	}
	return out, nil
}

// OwnerBalancesTx locks every account of one code and owner inside the
// caller's transaction and returns its balance per currency.
func OwnerBalancesTx(ctx context.Context, tx pgx.Tx, code string, owner uuid.UUID) (map[string]int64, error) {
	q := store.New(tx)
	accts, err := q.OwnerAccountsForUpdate(ctx, store.OwnerAccountsForUpdateParams{Code: code, OwnerID: uuid.NullUUID{UUID: owner, Valid: true}})
	if err != nil {
		return nil, err
	}
	out := make(map[string]int64, len(accts))
	for _, a := range accts {
		b, err := q.AccountBalance(ctx, a.ID)
		if err != nil {
			return nil, err
		}
		out[strings.TrimSpace(a.Currency)] = b
	}
	return out, nil
}

// BalanceOf returns an account's balance without locking it (0 when the
// account does not exist).
func BalanceOf(ctx context.Context, d store.DBTX, code string, owner uuid.UUID, currency string) (int64, error) {
	var b int64
	err := d.QueryRow(ctx, `SELECT COALESCE(sum(p.amount_minor), 0)::bigint FROM payments.accounts a
		JOIN payments.postings p ON p.account_id = a.id
		WHERE a.code = $1 AND a.owner_id IS NOT DISTINCT FROM $2 AND a.currency = $3`,
		code, uuid.NullUUID{UUID: owner, Valid: owner != uuid.Nil}, currency).Scan(&b)
	return b, err
}
