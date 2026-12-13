package api

import (
	"context"

	"github.com/benjipro-bayou/loop-media/backend/internal/ads"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// Advertiser self-service (ADR 0044).

func (h *Handlers) GetMyAdvertiser(ctx context.Context, _ GetMyAdvertiserRequestObject) (GetMyAdvertiserResponseObject, error) {
	a, err := h.S.Ads.MyAdvertiser(ctx)
	if err != nil {
		return nil, err
	}
	return GetMyAdvertiser200JSONResponse(advertiserOut(a)), nil
}

func (h *Handlers) ApplyAdvertiser(ctx context.Context, req ApplyAdvertiserRequestObject) (ApplyAdvertiserResponseObject, error) {
	b := req.Body
	in := ads.NewAdvertiser{Name: b.Name, Category: string(b.Category), Country: b.Country}
	if b.LicenceNumber != nil {
		in.LicenceNumber = *b.LicenceNumber
	}
	a, err := h.S.Ads.Apply(ctx, in)
	if err != nil {
		return nil, err
	}
	return ApplyAdvertiser201JSONResponse(advertiserOut(a)), nil
}

func (h *Handlers) ListMyCampaigns(ctx context.Context, req ListMyCampaignsRequestObject) (ListMyCampaignsResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	page, err := h.S.Ads.MyCampaigns(ctx, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	items := make([]Campaign, len(page.Items))
	for i, c := range page.Items {
		items[i] = campaignOut(c)
	}
	return ListMyCampaigns200JSONResponse{Items: items, NextCursor: page.NextCursor}, nil
}

func (h *Handlers) CreateMyCampaign(ctx context.Context, req CreateMyCampaignRequestObject) (CreateMyCampaignResponseObject, error) {
	b := req.Body
	in := ads.NewCampaign{Name: b.Name, Format: string(b.Format), VideoID: b.VideoId, LandingURL: b.LandingUrl,
		Countries: b.Countries, Currency: b.Budget.Currency, BudgetMinor: b.Budget.MinorUnits, StartsOn: b.StartsOn.Time, EndsOn: b.EndsOn.Time}
	if b.MinAge != nil {
		in.MinAge = *b.MinAge
	}
	if b.ExcludedTags != nil {
		in.ExcludedTags = *b.ExcludedTags
	}
	c, err := h.S.Ads.CreateMyCampaign(ctx, in)
	if err != nil {
		return nil, err
	}
	return CreateMyCampaign201JSONResponse(campaignOut(c)), nil
}

func (h *Handlers) GetMyBilling(ctx context.Context, _ GetMyBillingRequestObject) (GetMyBillingResponseObject, error) {
	b, err := h.S.Ads.MyBilling(ctx)
	if err != nil {
		return nil, err
	}
	return GetMyBilling200JSONResponse(billingOut(b)), nil
}
