package api

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/internal/payments"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// Finance portal reads: payouts, ledger overview, payee balances, journal.

func (h *Handlers) ListPayouts(ctx context.Context, req ListPayoutsRequestObject) (ListPayoutsResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	var f payments.PayoutFilter
	if req.Params.Status != nil {
		f.Status = payments.Status(*req.Params.Status)
	}
	if req.Params.PayeeId != nil {
		f.PayeeID = uuid.UUID(*req.Params.PayeeId)
	}
	page, err := h.S.Payments.ListPayouts(ctx, f, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	items := make([]Payout, len(page.Items))
	for i, p := range page.Items {
		items[i] = payoutOut(p)
	}
	return ListPayouts200JSONResponse{Items: items, NextCursor: page.NextCursor}, nil
}

func (h *Handlers) GetFinanceOverview(ctx context.Context, _ GetFinanceOverviewRequestObject) (GetFinanceOverviewResponseObject, error) {
	cs, err := h.S.Payments.Overview(ctx, time.Now())
	if err != nil {
		return nil, err
	}
	out := GetFinanceOverview200JSONResponse{Currencies: make([]CurrencyOverview, len(cs))}
	for i, c := range cs {
		out.Currencies[i] = CurrencyOverview{Currency: c.Currency, OwedToPayees: c.OwedToPayees, Payees: c.Payees, InTransit: c.InTransit,
			PendingApprovalCount: c.PendingApprovalCount, PendingApprovalAmount: c.PendingApprovalAmount,
			Approved30dCount: c.Approved30dCount, Approved30dAmount: c.Approved30dAmount}
	}
	return out, nil
}

func (h *Handlers) ListPayeeBalances(ctx context.Context, req ListPayeeBalancesRequestObject) (ListPayeeBalancesResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	page, err := h.S.Payments.Payees(ctx, req.Params.PayeeId, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	items := make([]PayeeBalance, len(page.Items))
	for i, p := range page.Items {
		items[i] = PayeeBalance{PayeeId: p.PayeeID, Currency: p.Currency, Available: p.Available, PendingApproval: p.PendingApproval,
			LastPayoutAt: p.LastPayoutAt, OpenedAt: p.OpenedAt}
	}
	return ListPayeeBalances200JSONResponse{Items: items, NextCursor: page.NextCursor}, nil
}

func (h *Handlers) ListJournalEntries(ctx context.Context, req ListJournalEntriesRequestObject) (ListJournalEntriesResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	page, err := h.S.Payments.Journal(ctx, req.Params.Reference, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	items := make([]JournalEntry, len(page.Items))
	for i, e := range page.Items {
		ps := make([]Posting, len(e.Postings))
		for k, p := range e.Postings {
			ps[k] = Posting{AccountCode: p.AccountCode, OwnerId: p.OwnerID, Currency: p.Currency, AmountMinor: p.AmountMinor}
		}
		items[i] = JournalEntry{Id: e.ID, Kind: e.Kind, Reference: e.Reference, CreatedBy: e.CreatedBy, CreatedAt: e.CreatedAt, Postings: ps}
	}
	return ListJournalEntries200JSONResponse{Items: items, NextCursor: page.NextCursor}, nil
}
