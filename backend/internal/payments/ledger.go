package payments

import (
	"context"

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
)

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
