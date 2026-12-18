package ads

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/ads/store"
	"github.com/benjipro-bayou/loop-media/backend/internal/audit"
	"github.com/benjipro-bayou/loop-media/backend/internal/payments"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/db"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// Billing (ADR 0019 "Billing and categories", ADR 0033 row 2). Advertisers
// prepay by bank transfer, which finance records as a top-up; finance can
// give a verified advertiser a credit line, set by one finance user and
// approved by another. Approving a campaign reserves its budget from the
// advertiser's money; the budget is recognised as ad revenue evenly over
// the campaign's days, when it is paused (the unspent part goes back) or
// after its last day. Every movement is a balanced entry on the payments
// ledger; no card details are ever collected.

// CurrencyBilling is an advertiser's money in one currency.
type CurrencyBilling struct {
	Currency string
	// Funds is prepaid money left (negative: owed under the credit line).
	Funds int64
	// CreditLimit is the approved credit line (0: none).
	CreditLimit int64
	// Reserved is budget committed to approved campaigns.
	Reserved int64
	// Spent is budget recognised as ad revenue.
	Spent int64
	// Available is what new campaign approvals can reserve: Funds + CreditLimit.
	Available int64
	// PendingCreditLimit is a credit line awaiting approval, if any.
	PendingCreditLimit *CreditLimitRequest
}

// Billing is an advertiser's money in every currency it uses.
type Billing struct {
	AdvertiserID uuid.UUID
	Currencies   []CurrencyBilling
}

// TopUp is a bank transfer finance recorded.
type TopUp struct {
	ID            uuid.UUID
	AdvertiserID  uuid.UUID
	Currency      string
	AmountMinor   int64
	BankReference string
	RecordedBy    uuid.UUID
	CreatedAt     time.Time
}

// CreditLimitRequest is a credit line set by one finance user, applied
// when a second approves it.
type CreditLimitRequest struct {
	ID           uuid.UUID
	AdvertiserID uuid.UUID
	Currency     string
	LimitMinor   int64
	Status       string // pending, approved
	RequestedBy  uuid.UUID
	ApprovedBy   *uuid.UUID
	CreatedAt    time.Time
	ApprovedAt   *time.Time
}

// Credit limit request statuses.
const (
	CreditPending  = "pending"
	CreditApproved = "approved"
)

// MaxCreditLimitMinor caps a credit line (100 million in major units).
const MaxCreditLimitMinor = 10_000_000_000

// SystemActor records ledger entries made by the settle job.
var SystemActor = uuid.Nil

func toTopUp(t store.AdsTopUp) TopUp {
	return TopUp{ID: t.ID, AdvertiserID: t.AdvertiserID, Currency: t.Currency, AmountMinor: t.AmountMinor, BankReference: t.BankReference,
		RecordedBy: t.RecordedBy, CreatedAt: t.CreatedAt}
}

func toCreditRequest(r store.AdsCreditLimitRequest) CreditLimitRequest {
	out := CreditLimitRequest{ID: r.ID, AdvertiserID: r.AdvertiserID, Currency: r.Currency, LimitMinor: r.LimitMinor, Status: r.Status,
		RequestedBy: r.RequestedBy, CreatedAt: r.CreatedAt, ApprovedAt: r.ApprovedAt}
	if r.ApprovedBy.Valid {
		id := r.ApprovedBy.UUID
		out.ApprovedBy = &id
	}
	return out
}

// authorizeFinance: finance role and a recent MFA sign-in.
func (s *service) authorizeFinance(ctx context.Context) (authz.Principal, error) {
	p, err := authz.RequireRole(ctx, authz.RoleFinance)
	if err != nil {
		return p, err
	}
	return p, s.stepUp.Check(p)
}

// authorizeRead: ads ops or finance, with a recent MFA sign-in.
func (s *service) authorizeRead(ctx context.Context) (authz.Principal, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return p, err
	}
	if !p.HasRole(authz.RoleAds) && !p.HasRole(authz.RoleFinance) {
		return p, httpx.Forbidden("requires the ads or finance role")
	}
	return p, s.stepUp.Check(p)
}

func validMoney(currency string, amount int64, field string, allowZero bool) error {
	if !currencyCode.MatchString(currency) {
		return httpx.Validation("", httpx.FieldError{Field: field + ".currency", Message: "must be an ISO 4217 code"})
	}
	if amount < 0 || (amount == 0 && !allowZero) {
		return httpx.Validation("", httpx.FieldError{Field: field + ".minor_units", Message: "must be at least 1"})
	}
	return nil
}

func (s *service) Billing(ctx context.Context, advertiserID uuid.UUID) (Billing, error) {
	if _, err := s.authorizeRead(ctx); err != nil {
		return Billing{}, err
	}
	return s.billing(ctx, advertiserID)
}

func (s *service) billing(ctx context.Context, advertiserID uuid.UUID) (Billing, error) {
	out := Billing{AdvertiserID: advertiserID, Currencies: []CurrencyBilling{}}
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if _, err := q.GetAdvertiser(ctx, advertiserID); errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("")
		} else if err != nil {
			return err
		}
		pending := map[string]CreditLimitRequest{}
		reqs, err := q.PendingCreditLimitRequests(ctx, advertiserID)
		if err != nil {
			return err
		}
		for _, r := range reqs {
			pending[r.Currency] = toCreditRequest(r)
		}
		currencies, err := q.BillingCurrencies(ctx, advertiserID)
		if err != nil {
			return err
		}
		for _, r := range reqs {
			if !contains(currencies, r.Currency) {
				currencies = append(currencies, r.Currency)
			}
		}
		for _, cur := range currencies {
			cb, err := currencyBilling(ctx, tx, q, advertiserID, cur)
			if err != nil {
				return err
			}
			if r, ok := pending[cur]; ok {
				cb.PendingCreditLimit = &r
			}
			out.Currencies = append(out.Currencies, cb)
		}
		return nil
	})
	return out, err
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// currencyBilling reads (and locks) the advertiser's balance in one
// currency inside tx.
func currencyBilling(ctx context.Context, tx pgx.Tx, q *store.Queries, advertiserID uuid.UUID, currency string) (CurrencyBilling, error) {
	bal, err := payments.BalanceTx(ctx, tx, payments.AccountAdvertiserBalance, advertiserID, currency)
	if err != nil {
		return CurrencyBilling{}, err
	}
	limit, err := q.CreditLimit(ctx, store.CreditLimitParams{AdvertiserID: advertiserID, Currency: currency})
	if err != nil {
		return CurrencyBilling{}, err
	}
	rs, err := q.ReservedByCurrency(ctx, store.ReservedByCurrencyParams{AdvertiserID: advertiserID, Currency: currency})
	if err != nil {
		return CurrencyBilling{}, err
	}
	funds := -bal // the account is a liability: credits are negative
	return CurrencyBilling{Currency: currency, Funds: funds, CreditLimit: limit, Reserved: rs.Reserved, Spent: rs.Spent, Available: funds + limit}, nil
}

func (s *service) TopUp(ctx context.Context, advertiserID uuid.UUID, currency string, amount int64, bankReference string) (TopUp, error) {
	p, err := s.authorizeFinance(ctx)
	if err != nil {
		return TopUp{}, err
	}
	if err := validMoney(currency, amount, "amount", false); err != nil {
		return TopUp{}, err
	}
	bankReference = strings.TrimSpace(bankReference)
	if n := utf8.RuneCountInString(bankReference); n < 1 || n > 80 {
		return TopUp{}, httpx.Validation("", httpx.FieldError{Field: "bank_reference", Message: "must be 1 to 80 characters"})
	}
	var out TopUp
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if _, err := q.GetAdvertiserForUpdate(ctx, advertiserID); errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("")
		} else if err != nil {
			return err
		}
		t, err := q.InsertTopUp(ctx, store.InsertTopUpParams{ID: uuid.New(), AdvertiserID: advertiserID, Currency: currency, AmountMinor: amount,
			BankReference: bankReference, RecordedBy: p.UserID})
		if err != nil {
			return err
		}
		if err := payments.PostTx(ctx, tx, "ad_top_up", t.ID, p.UserID, currency,
			payments.Leg{Code: payments.AccountBankClearing, Amount: amount},
			payments.Leg{Code: payments.AccountAdvertiserBalance, Owner: advertiserID, Amount: -amount}); err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Entry{ActorID: p.UserID, Action: "advertiser.topped_up", SubjectType: "advertiser", SubjectID: advertiserID,
			Details: map[string]any{"top_up_id": t.ID.String(), "currency": currency, "amount_minor": amount, "bank_reference": bankReference}}); err != nil {
			return err
		}
		out = toTopUp(t)
		return nil
	})
	return out, err
}

func (s *service) RequestCreditLimit(ctx context.Context, advertiserID uuid.UUID, currency string, limit int64) (CreditLimitRequest, error) {
	p, err := s.authorizeFinance(ctx)
	if err != nil {
		return CreditLimitRequest{}, err
	}
	if err := validMoney(currency, limit, "limit", true); err != nil {
		return CreditLimitRequest{}, err
	}
	if limit > MaxCreditLimitMinor {
		return CreditLimitRequest{}, httpx.Validation("", httpx.FieldError{Field: "limit.minor_units", Message: "is above the largest credit line"})
	}
	var out CreditLimitRequest
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		a, err := q.GetAdvertiserForUpdate(ctx, advertiserID)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("")
		}
		if err != nil {
			return err
		}
		if a.KybStatus != KYBVerified && limit > 0 {
			return httpx.Unprocessable("advertiser-not-verified", "Advertiser not verified", "only verified advertisers get a credit line")
		}
		r, err := q.InsertCreditLimitRequest(ctx, store.InsertCreditLimitRequestParams{ID: uuid.New(), AdvertiserID: advertiserID, Currency: currency,
			LimitMinor: limit, RequestedBy: p.UserID})
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.Conflict("a credit line for this currency is already awaiting approval")
		}
		if err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Entry{ActorID: p.UserID, Action: "credit_limit.requested", SubjectType: "advertiser", SubjectID: advertiserID,
			Details: map[string]any{"request_id": r.ID.String(), "currency": currency, "limit_minor": limit}}); err != nil {
			return err
		}
		out = toCreditRequest(r)
		return nil
	})
	return out, err
}

func (s *service) ApproveCreditLimit(ctx context.Context, requestID uuid.UUID) (CreditLimitRequest, error) {
	p, err := s.authorizeFinance(ctx)
	if err != nil {
		return CreditLimitRequest{}, err
	}
	var out CreditLimitRequest
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		r, err := q.GetCreditLimitRequestForUpdate(ctx, requestID)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("")
		}
		if err != nil {
			return err
		}
		if r.RequestedBy == p.UserID {
			return httpx.Forbidden("the approver must be a different user from the requester")
		}
		if r.Status != CreditPending {
			return httpx.Conflict("the credit line is not awaiting approval")
		}
		a, err := q.GetAdvertiserForUpdate(ctx, r.AdvertiserID)
		if err != nil {
			return err
		}
		if a.KybStatus != KYBVerified && r.LimitMinor > 0 {
			return httpx.Unprocessable("advertiser-not-verified", "Advertiser not verified", "only verified advertisers get a credit line")
		}
		r, err = q.ApproveCreditLimitRequest(ctx, store.ApproveCreditLimitRequestParams{ID: requestID, ApprovedBy: uuid.NullUUID{UUID: p.UserID, Valid: true}})
		if err != nil {
			return err
		}
		if err := q.SetCreditLimit(ctx, store.SetCreditLimitParams{AdvertiserID: r.AdvertiserID, Currency: r.Currency, LimitMinor: r.LimitMinor, RequestID: r.ID}); err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Entry{ActorID: p.UserID, Action: "credit_limit.approved", SubjectType: "advertiser", SubjectID: r.AdvertiserID,
			Details: map[string]any{"request_id": r.ID.String(), "currency": r.Currency, "limit_minor": r.LimitMinor, "requested_by": r.RequestedBy.String()}}); err != nil {
			return err
		}
		out = toCreditRequest(r)
		return nil
	})
	return out, err
}

func (s *service) CreditLimitRequests(ctx context.Context, status string, after *httpx.Cursor, limit int) (httpx.Page[CreditLimitRequest], error) {
	if _, err := s.authorizeFinance(ctx); err != nil {
		return httpx.Page[CreditLimitRequest]{}, err
	}
	if status == "" {
		status = CreditPending
	}
	if status != CreditPending && status != CreditApproved {
		return httpx.Page[CreditLimitRequest]{}, httpx.Validation("", httpx.FieldError{Field: "status", Message: "must be pending or approved"})
	}
	arg := store.ListCreditLimitRequestsParams{Status: status, RowLimit: httpx.RowLimit(limit)}
	if after != nil {
		arg.AfterAt = &after.At
		arg.AfterID = uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.q.ListCreditLimitRequests(ctx, arg)
	if err != nil {
		return httpx.Page[CreditLimitRequest]{}, err
	}
	out := make([]CreditLimitRequest, len(rows))
	for i, r := range rows {
		out[i] = toCreditRequest(r)
	}
	return httpx.BuildPage(out, limit, cursorOf(func(r CreditLimitRequest) (time.Time, uuid.UUID) { return r.CreatedAt, r.ID })), nil
}

// reserve commits the rest of a campaign's budget from the advertiser's
// money when it is approved; 422 when the money and credit line do not
// cover it.
func reserve(ctx context.Context, tx pgx.Tx, q *store.Queries, c store.AdsCampaign, by uuid.UUID) error {
	need := c.BudgetMinor - c.SpentMinor - c.ReservedMinor
	if need <= 0 {
		return nil
	}
	cb, err := currencyBilling(ctx, tx, q, c.AdvertiserID, c.Currency)
	if err != nil {
		return err
	}
	if cb.Available < need {
		return httpx.Unprocessable("insufficient-funds", "Insufficient funds",
			"the advertiser's prepaid balance and credit line do not cover this campaign's budget; finance can record a top-up")
	}
	if err := payments.PostTx(ctx, tx, "ad_reserve", c.ID, by, c.Currency,
		payments.Leg{Code: payments.AccountAdvertiserBalance, Owner: c.AdvertiserID, Amount: need},
		payments.Leg{Code: payments.AccountAdReserve, Owner: c.ID, Amount: -need}); err != nil {
		return err
	}
	return q.SetCampaignMoney(ctx, store.SetCampaignMoneyParams{ID: c.ID, ReservedMinor: c.ReservedMinor + need, SpentMinor: c.SpentMinor})
}

// Earned is the part of a budget recognised by the start of day `today`:
// the budget spread evenly over the campaign's days, counting the days
// before today.
func Earned(budget int64, startsOn, endsOn, today time.Time) int64 {
	days := int64(endsOn.Sub(startsOn).Hours()/24) + 1
	done := int64(today.Sub(startsOn).Hours() / 24)
	switch {
	case done <= 0:
		return 0
	case done >= days:
		return budget
	}
	return budget * done / days
}

// settle recognises what the campaign has earned by today and, when
// release is set (pause) or the campaign has ended, returns the rest of
// the reserve to the advertiser.
func settle(ctx context.Context, tx pgx.Tx, q *store.Queries, c store.AdsCampaign, today time.Time, release bool, by uuid.UUID) error {
	if c.ReservedMinor == 0 {
		return nil
	}
	ended := !today.Before(c.EndsOn.Time.AddDate(0, 0, 1))
	spend := Earned(c.BudgetMinor, c.StartsOn.Time, c.EndsOn.Time, today) - c.SpentMinor
	if ended {
		spend = c.ReservedMinor
	}
	spend = max(0, min(spend, c.ReservedMinor))
	back := int64(0)
	if release {
		back = c.ReservedMinor - spend
	}
	if spend > 0 {
		if err := payments.PostTx(ctx, tx, "ad_spend", c.ID, by, c.Currency,
			payments.Leg{Code: payments.AccountAdReserve, Owner: c.ID, Amount: spend},
			payments.Leg{Code: payments.AccountAdRevenue, Amount: -spend}); err != nil {
			return err
		}
	}
	if back > 0 {
		if err := payments.PostTx(ctx, tx, "ad_release", c.ID, by, c.Currency,
			payments.Leg{Code: payments.AccountAdReserve, Owner: c.ID, Amount: back},
			payments.Leg{Code: payments.AccountAdvertiserBalance, Owner: c.AdvertiserID, Amount: -back}); err != nil {
			return err
		}
	}
	return q.SetCampaignMoney(ctx, store.SetCampaignMoneyParams{ID: c.ID, ReservedMinor: c.ReservedMinor - spend - back, SpentMinor: c.SpentMinor + spend})
}

// SettleEnded recognises the whole remaining reserve of every campaign
// past its last day (daily job; safe to run often and on many replicas).
func SettleEnded(ctx context.Context, pool *pgxpool.Pool, now time.Time) (int, error) {
	today := time.Date(now.UTC().Year(), now.UTC().Month(), now.UTC().Day(), 0, 0, 0, 0, time.UTC)
	n := 0
	for {
		var batch int
		err := db.InTx(ctx, pool, func(tx pgx.Tx) error {
			q := store.New(tx)
			rows, err := q.EndedReservedCampaigns(ctx, store.EndedReservedCampaignsParams{Today: date(today), RowLimit: 100})
			if err != nil {
				return err
			}
			batch = len(rows)
			for _, c := range rows {
				if err := settle(ctx, tx, q, c, today, true, SystemActor); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return n, err
		}
		n += batch
		if batch < 100 {
			return n, nil
		}
	}
}
