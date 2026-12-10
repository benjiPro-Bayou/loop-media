// Package payments owns the double-entry ledger and payouts. Every money
// movement is a balanced journal entry; ledger rows are append-only
// (enforced by database triggers). Payouts need two different finance
// users (maker-checker) and step-up MFA for both.
package payments

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/audit"
	"github.com/benjipro-bayou/loop-media/backend/internal/payments/store"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/db"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// Ledger account codes.
const (
	AccountPayeeLiability   = "payee_liability"    // what the platform owes a payee
	AccountPayoutsInTransit = "payouts_in_transit" // approved for payout, not yet settled
)

// Status is a payout status.
type Status string

// Payout statuses.
const (
	StatusPendingApproval Status = "pending_approval"
	StatusApproved        Status = "approved"
)

// Money is an amount in a currency's minor unit.
type Money struct {
	Currency   string
	MinorUnits int64
}

// Payout is a request to pay a payee.
type Payout struct {
	ID          uuid.UUID
	PayeeID     uuid.UUID
	Amount      Money
	Reference   string
	Status      Status
	RequestedBy uuid.UUID
	ApprovedBy  *uuid.UUID
	CreatedAt   time.Time
}

// PayoutRequest is the input to Service.RequestPayout.
type PayoutRequest struct {
	PayeeID   uuid.UUID
	Amount    Money
	Reference string
}

// Service is the payments module's public interface.
type Service interface {
	RequestPayout(ctx context.Context, in PayoutRequest) (Payout, error)
	ApprovePayout(ctx context.Context, id uuid.UUID) (Payout, error)
	// ListPayouts lists payouts, newest first. Finance only.
	ListPayouts(ctx context.Context, f PayoutFilter, after *httpx.Cursor, limit int) (httpx.Page[Payout], error)
	// Overview sums the ledger and payouts per currency. Finance only.
	Overview(ctx context.Context, now time.Time) ([]CurrencyOverview, error)
	// Payees lists payee balances, newest account first. Finance only.
	Payees(ctx context.Context, payee *uuid.UUID, after *httpx.Cursor, limit int) (httpx.Page[PayeeBalance], error)
	// Journal lists journal entries with their postings, newest first.
	// Finance only.
	Journal(ctx context.Context, reference *uuid.UUID, after *httpx.Cursor, limit int) (httpx.Page[JournalEntry], error)
}

var payoutStatuses = []store.PaymentsPayoutStatus{store.PaymentsPayoutStatusPendingApproval, store.PaymentsPayoutStatusApproved,
	store.PaymentsPayoutStatusSent, store.PaymentsPayoutStatusSettled, store.PaymentsPayoutStatusFailed}

// PayoutFilter narrows ListPayouts. Zero values match everything.
type PayoutFilter struct {
	Status  Status
	PayeeID uuid.UUID
}

// CurrencyOverview is the finance overview for one currency.
type CurrencyOverview struct {
	Currency string
	// OwedToPayees is the payee liability: earned, not yet paid out.
	OwedToPayees int64
	// Payees is the number of payee accounts in this currency.
	Payees int64
	// InTransit is approved or requested payouts not yet settled.
	InTransit int64
	// PendingApproval counts and sums payouts waiting for a checker.
	PendingApprovalCount, PendingApprovalAmount int64
	// Approved30d sums payouts approved in the last 30 days.
	Approved30dCount, Approved30dAmount int64
}

// PayeeBalance is one payee account.
type PayeeBalance struct {
	PayeeID  uuid.UUID
	Currency string
	// Available is what the platform owes the payee now.
	Available int64
	// PendingApproval is requested payouts waiting for a checker (already
	// moved out of Available).
	PendingApproval int64
	LastPayoutAt    *time.Time
	OpenedAt        time.Time
	accountID       uuid.UUID
}

// JournalEntry is one balanced ledger entry.
type JournalEntry struct {
	ID        uuid.UUID
	Kind      string
	Reference uuid.UUID
	CreatedBy uuid.UUID
	CreatedAt time.Time
	Postings  []Posting
}

// Posting is one leg of a journal entry (debit positive).
type Posting struct {
	AccountCode string
	OwnerID     *uuid.UUID
	Currency    string
	AmountMinor int64
}

// New returns the PostgreSQL-backed service.
func New(pool *pgxpool.Pool, stepUp authz.StepUpPolicy) Service {
	return &service{pool: pool, q: store.New(pool), stepUp: stepUp}
}

type service struct {
	pool   *pgxpool.Pool
	q      *store.Queries
	stepUp authz.StepUpPolicy
}

var currencyCode = regexp.MustCompile(`^[A-Z]{3}$`)

func toPayout(p store.PaymentsPayout) Payout {
	out := Payout{ID: p.ID, PayeeID: p.PayeeID, Amount: Money{Currency: p.Currency, MinorUnits: p.AmountMinor},
		Reference: p.Reference, Status: Status(p.Status), RequestedBy: p.RequestedBy, CreatedAt: p.CreatedAt}
	if p.ApprovedBy.Valid {
		id := p.ApprovedBy.UUID
		out.ApprovedBy = &id
	}
	return out
}

// authorizeFinance checks role and step-up MFA in the service layer.
func (s *service) authorizeFinance(ctx context.Context) (authz.Principal, error) {
	p, err := authz.RequireRole(ctx, authz.RoleFinance)
	if err != nil {
		return p, err
	}
	return p, s.stepUp.Check(p)
}

func (s *service) RequestPayout(ctx context.Context, in PayoutRequest) (Payout, error) {
	p, err := s.authorizeFinance(ctx)
	if err != nil {
		return Payout{}, err
	}
	if !currencyCode.MatchString(in.Amount.Currency) {
		return Payout{}, httpx.Validation("", httpx.FieldError{Field: "amount.currency", Message: "must be an ISO 4217 code"})
	}
	if in.Amount.MinorUnits < 1 {
		return Payout{}, httpx.Validation("", httpx.FieldError{Field: "amount.minor_units", Message: "must be at least 1"})
	}
	var out Payout
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		payee, err := q.EnsureAccount(ctx, store.EnsureAccountParams{
			ID: uuid.New(), Code: AccountPayeeLiability, OwnerID: uuid.NullUUID{UUID: in.PayeeID, Valid: true}, Currency: in.Amount.Currency,
		})
		if err != nil {
			return err
		}
		transit, err := q.EnsureAccount(ctx, store.EnsureAccountParams{
			ID: uuid.New(), Code: AccountPayoutsInTransit, Currency: in.Amount.Currency,
		})
		if err != nil {
			return err
		}
		// Lock the payee account so two payouts cannot spend one balance.
		if _, err := q.LockAccount(ctx, payee.ID); err != nil {
			return err
		}
		bal, err := q.AccountBalance(ctx, payee.ID)
		if err != nil {
			return err
		}
		owed := -bal // liability: credits are negative
		if owed < in.Amount.MinorUnits {
			return httpx.Unprocessable("insufficient-balance", "Insufficient balance", "the payee's available balance is lower than the payout")
		}
		po, err := q.InsertPayout(ctx, store.InsertPayoutParams{
			ID: uuid.New(), PayeeID: in.PayeeID, Currency: in.Amount.Currency, AmountMinor: in.Amount.MinorUnits,
			Reference: in.Reference, RequestedBy: p.UserID,
		})
		if err != nil {
			return err
		}
		if err := post(ctx, q, "payout_requested", po.ID, p.UserID, in.Amount.Currency,
			leg{payee.ID, in.Amount.MinorUnits}, leg{transit.ID, -in.Amount.MinorUnits}); err != nil {
			return err
		}
		if _, err := events.Write(ctx, tx, events.Event{Subject: events.SubjectPayoutRequested, Payload: map[string]any{
			"payout_id": po.ID, "payee_id": po.PayeeID, "currency": po.Currency, "amount_minor": po.AmountMinor,
		}}); err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Entry{
			ActorID: p.UserID, Action: audit.ActionPayoutRequested, SubjectType: "payout", SubjectID: po.ID,
			Details: map[string]any{"payee_id": po.PayeeID, "currency": po.Currency, "amount_minor": po.AmountMinor, "reference": po.Reference},
		}); err != nil {
			return err
		}
		out = toPayout(po)
		return nil
	})
	return out, err
}

func (s *service) ApprovePayout(ctx context.Context, id uuid.UUID) (Payout, error) {
	p, err := s.authorizeFinance(ctx)
	if err != nil {
		return Payout{}, err
	}
	var out Payout
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		po, err := q.GetPayoutForUpdate(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("")
		}
		if err != nil {
			return err
		}
		if po.RequestedBy == p.UserID {
			return httpx.Forbidden("the approver must be a different user from the requester")
		}
		if po.Status != store.PaymentsPayoutStatusPendingApproval {
			return httpx.Conflict("the payout is not awaiting approval")
		}
		po, err = q.ApprovePayout(ctx, store.ApprovePayoutParams{ID: id, ApprovedBy: uuid.NullUUID{UUID: p.UserID, Valid: true}})
		if err != nil {
			return err
		}
		if _, err := events.Write(ctx, tx, events.Event{Subject: events.SubjectPayoutApproved, Payload: map[string]any{
			"payout_id": po.ID, "payee_id": po.PayeeID, "currency": po.Currency, "amount_minor": po.AmountMinor,
		}}); err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Entry{
			ActorID: p.UserID, Action: audit.ActionPayoutApproved, SubjectType: "payout", SubjectID: po.ID,
			Details: map[string]any{"payee_id": po.PayeeID, "currency": po.Currency, "amount_minor": po.AmountMinor, "requested_by": po.RequestedBy},
		}); err != nil {
			return err
		}
		out = toPayout(po)
		return nil
	})
	return out, err
}

type leg struct {
	account uuid.UUID
	amount  int64
}

// post writes one journal entry. The database rejects it at commit unless
// it balances.
func post(ctx context.Context, q *store.Queries, kind string, ref, by uuid.UUID, currency string, legs ...leg) error {
	je := uuid.New()
	if err := q.InsertJournalEntry(ctx, store.InsertJournalEntryParams{ID: je, Kind: kind, Reference: ref, CreatedBy: by}); err != nil {
		return err
	}
	for _, l := range legs {
		if err := q.InsertPosting(ctx, store.InsertPostingParams{
			ID: uuid.New(), JournalEntryID: je, AccountID: l.account, AmountMinor: l.amount, Currency: currency,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *service) ListPayouts(ctx context.Context, f PayoutFilter, after *httpx.Cursor, limit int) (httpx.Page[Payout], error) {
	if _, err := s.authorizeFinance(ctx); err != nil {
		return httpx.Page[Payout]{}, err
	}
	arg := store.ListPayoutsParams{RowLimit: httpx.RowLimit(limit)}
	if f.Status != "" {
		st := store.PaymentsPayoutStatus(f.Status)
		if !slices.Contains(payoutStatuses, st) {
			return httpx.Page[Payout]{}, httpx.Validation("", httpx.FieldError{Field: "status", Message: "unknown payout status"})
		}
		arg.Status = store.NullPaymentsPayoutStatus{PaymentsPayoutStatus: st, Valid: true}
	}
	if f.PayeeID != uuid.Nil {
		arg.PayeeID = uuid.NullUUID{UUID: f.PayeeID, Valid: true}
	}
	if after != nil {
		arg.AfterAt = &after.At
		arg.AfterID = uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.q.ListPayouts(ctx, arg)
	if err != nil {
		return httpx.Page[Payout]{}, err
	}
	out := make([]Payout, len(rows))
	for i, r := range rows {
		out[i] = toPayout(r)
	}
	return httpx.BuildPage(out, limit, func(p Payout) httpx.Cursor { return httpx.Cursor{At: p.CreatedAt, ID: p.ID} }), nil
}

func (s *service) Overview(ctx context.Context, now time.Time) ([]CurrencyOverview, error) {
	if _, err := s.authorizeFinance(ctx); err != nil {
		return nil, err
	}
	byCur := map[string]*CurrencyOverview{}
	get := func(c string) *CurrencyOverview {
		if byCur[c] == nil {
			byCur[c] = &CurrencyOverview{Currency: c}
		}
		return byCur[c]
	}
	bals, err := s.q.BalancesByCode(ctx)
	if err != nil {
		return nil, err
	}
	for _, b := range bals {
		switch b.Code {
		case AccountPayeeLiability: // credit balance: negative
			o := get(b.Currency)
			o.OwedToPayees, o.Payees = -b.Balance, b.Owners
		case AccountPayoutsInTransit:
			get(b.Currency).InTransit = -b.Balance
		}
	}
	totals, err := s.q.PayoutTotals(ctx, now.Add(-30*24*time.Hour))
	if err != nil {
		return nil, err
	}
	for _, t := range totals {
		o := get(t.Currency)
		switch Status(t.Status) {
		case StatusPendingApproval:
			o.PendingApprovalCount, o.PendingApprovalAmount = t.N, t.Amount
		case StatusApproved:
			o.Approved30dCount, o.Approved30dAmount = t.N, t.Amount
		}
	}
	out := make([]CurrencyOverview, 0, len(byCur))
	for _, o := range byCur {
		out = append(out, *o)
	}
	slices.SortFunc(out, func(a, b CurrencyOverview) int { return strings.Compare(a.Currency, b.Currency) })
	return out, nil
}

func (s *service) Payees(ctx context.Context, payee *uuid.UUID, after *httpx.Cursor, limit int) (httpx.Page[PayeeBalance], error) {
	if _, err := s.authorizeFinance(ctx); err != nil {
		return httpx.Page[PayeeBalance]{}, err
	}
	arg := store.ListPayeeAccountsParams{RowLimit: httpx.RowLimit(limit)}
	if payee != nil {
		arg.OwnerID = uuid.NullUUID{UUID: *payee, Valid: true}
	}
	if after != nil {
		arg.AfterAt = &after.At
		arg.AfterID = uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.q.ListPayeeAccounts(ctx, arg)
	if err != nil {
		return httpx.Page[PayeeBalance]{}, err
	}
	out := make([]PayeeBalance, len(rows))
	for i, r := range rows {
		out[i] = PayeeBalance{PayeeID: r.OwnerID.UUID, Currency: r.Currency, Available: -r.Balance, PendingApproval: r.Pending,
			OpenedAt: r.CreatedAt, accountID: r.ID}
		if r.LastPayoutAt.Unix() != 0 { // epoch: never paid out
			t := r.LastPayoutAt
			out[i].LastPayoutAt = &t
		}
	}
	return httpx.BuildPage(out, limit, func(p PayeeBalance) httpx.Cursor { return httpx.Cursor{At: p.OpenedAt, ID: p.accountID} }), nil
}

func (s *service) Journal(ctx context.Context, reference *uuid.UUID, after *httpx.Cursor, limit int) (httpx.Page[JournalEntry], error) {
	if _, err := s.authorizeFinance(ctx); err != nil {
		return httpx.Page[JournalEntry]{}, err
	}
	arg := store.ListJournalEntriesParams{RowLimit: httpx.RowLimit(limit)}
	if reference != nil {
		arg.Reference = uuid.NullUUID{UUID: *reference, Valid: true}
	}
	if after != nil {
		arg.AfterAt = &after.At
		arg.AfterID = uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.q.ListJournalEntries(ctx, arg)
	if err != nil {
		return httpx.Page[JournalEntry]{}, err
	}
	ids := make([]uuid.UUID, len(rows))
	out := make([]JournalEntry, len(rows))
	at := make(map[uuid.UUID]int, len(rows))
	for i, r := range rows {
		ids[i], at[r.ID] = r.ID, i
		out[i] = JournalEntry{ID: r.ID, Kind: r.Kind, Reference: r.Reference, CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt, Postings: []Posting{}}
	}
	if len(ids) > 0 {
		legs, err := s.q.PostingsForEntries(ctx, ids)
		if err != nil {
			return httpx.Page[JournalEntry]{}, err
		}
		for _, l := range legs {
			p := Posting{AccountCode: l.Code, Currency: l.Currency, AmountMinor: l.AmountMinor}
			if l.OwnerID.Valid {
				o := l.OwnerID.UUID
				p.OwnerID = &o
			}
			e := &out[at[l.JournalEntryID]]
			e.Postings = append(e.Postings, p)
		}
	}
	return httpx.BuildPage(out, limit, func(e JournalEntry) httpx.Cursor { return httpx.Cursor{At: e.CreatedAt, ID: e.ID} }), nil
}
