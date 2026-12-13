package api

import (
	"context"

	"github.com/benjipro-bayou/loop-media/backend/internal/ads"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// Advertiser billing (ADR 0019 "Billing and categories"): prepaid top-ups,
// credit lines with maker-checker approval, money per currency.

func creditLimitRequestOut(r ads.CreditLimitRequest) CreditLimitRequest {
	out := CreditLimitRequest{Id: r.ID, AdvertiserId: r.AdvertiserID, Status: CreditLimitRequestStatus(r.Status),
		RequestedBy: r.RequestedBy, ApprovedBy: r.ApprovedBy, CreatedAt: r.CreatedAt, ApprovedAt: r.ApprovedAt}
	out.Limit.Currency, out.Limit.MinorUnits = r.Currency, r.LimitMinor
	return out
}

func (h *Handlers) GetAdvertiserBilling(ctx context.Context, req GetAdvertiserBillingRequestObject) (GetAdvertiserBillingResponseObject, error) {
	b, err := h.S.Ads.Billing(ctx, req.AdvertiserId)
	if err != nil {
		return nil, err
	}
	return GetAdvertiserBilling200JSONResponse(billingOut(b)), nil
}

func billingOut(b ads.Billing) AdvertiserBilling {
	out := AdvertiserBilling{AdvertiserId: b.AdvertiserID, Currencies: make([]CurrencyBilling, len(b.Currencies))}
	for i, c := range b.Currencies {
		out.Currencies[i] = CurrencyBilling{Currency: c.Currency, Funds: c.Funds, CreditLimit: c.CreditLimit, Reserved: c.Reserved,
			Spent: c.Spent, Available: c.Available}
		if c.PendingCreditLimit != nil {
			p := creditLimitRequestOut(*c.PendingCreditLimit)
			out.Currencies[i].PendingCreditLimit = &p
		}
	}
	return out
}

func (h *Handlers) RecordTopUp(ctx context.Context, req RecordTopUpRequestObject) (RecordTopUpResponseObject, error) {
	b := req.Body
	t, err := h.S.Ads.TopUp(ctx, req.AdvertiserId, b.Amount.Currency, b.Amount.MinorUnits, b.BankReference)
	if err != nil {
		return nil, err
	}
	return RecordTopUp201JSONResponse{Id: t.ID, AdvertiserId: t.AdvertiserID, Amount: Money{Currency: t.Currency, MinorUnits: t.AmountMinor},
		BankReference: t.BankReference, RecordedBy: t.RecordedBy, CreatedAt: t.CreatedAt}, nil
}

func (h *Handlers) RequestCreditLimit(ctx context.Context, req RequestCreditLimitRequestObject) (RequestCreditLimitResponseObject, error) {
	r, err := h.S.Ads.RequestCreditLimit(ctx, req.AdvertiserId, req.Body.Limit.Currency, req.Body.Limit.MinorUnits)
	if err != nil {
		return nil, err
	}
	return RequestCreditLimit201JSONResponse(creditLimitRequestOut(r)), nil
}

func (h *Handlers) ListCreditLimitRequests(ctx context.Context, req ListCreditLimitRequestsRequestObject) (ListCreditLimitRequestsResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	status := ads.CreditPending
	if req.Params.Status != nil {
		status = string(*req.Params.Status)
	}
	page, err := h.S.Ads.CreditLimitRequests(ctx, status, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	items := make([]CreditLimitRequest, len(page.Items))
	for i, r := range page.Items {
		items[i] = creditLimitRequestOut(r)
	}
	return ListCreditLimitRequests200JSONResponse{Items: items, NextCursor: page.NextCursor}, nil
}

func (h *Handlers) ApproveCreditLimit(ctx context.Context, req ApproveCreditLimitRequestObject) (ApproveCreditLimitResponseObject, error) {
	r, err := h.S.Ads.ApproveCreditLimit(ctx, req.RequestId)
	if err != nil {
		return nil, err
	}
	return ApproveCreditLimit200JSONResponse(creditLimitRequestOut(r)), nil
}
