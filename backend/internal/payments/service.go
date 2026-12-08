// Package payments owns the double-entry ledger and payouts. Every money
// movement is a balanced journal entry; ledger rows are append-only
// (enforced by database triggers). Payouts need two different finance
// users (maker-checker) and step-up MFA for both.
package payments

import (
	"context"
	"errors"
	"regexp"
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
