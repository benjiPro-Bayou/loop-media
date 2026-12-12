package api

import (
	"context"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/benjipro-bayou/loop-media/backend/internal/ads"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// Ads operations (business portal, design O2 Ads ops): advertisers, KYB and
// campaign review.

func advertiserOut(a ads.Advertiser) Advertiser {
	return Advertiser{Id: a.ID, Name: a.Name, Category: AdvertiserCategory(a.Category), Country: a.Country, AccountId: a.AccountID,
		KybStatus: KybStatus(a.KYBStatus), KybNote: a.KYBNote, KybDecidedAt: a.KYBDecidedAt, CreatedAt: a.CreatedAt, LicenceNumber: a.LicenceNumber}
}

func campaignOut(c ads.Campaign) Campaign {
	out := Campaign{Id: c.ID, AdvertiserId: c.AdvertiserID, Name: c.Name, Format: CampaignFormat(c.Format), VideoId: c.VideoID,
		LandingUrl: c.LandingURL, Countries: c.Countries, MinAge: c.MinAge, Budget: Money{Currency: c.Currency, MinorUnits: c.BudgetMinor},
		StartsOn: openapi_types.Date{Time: c.StartsOn}, EndsOn: openapi_types.Date{Time: c.EndsOn}, Status: CampaignStatus(c.Status),
		ReviewNote: c.ReviewNote, ReviewedAt: c.ReviewedAt, CreatedAt: c.CreatedAt, ExcludedTags: c.ExcludedTags}
	if out.Countries == nil {
		out.Countries = []string{}
	}
	if out.ExcludedTags == nil {
		out.ExcludedTags = []string{}
	}
	if c.ReviewReason != "" {
		r := c.ReviewReason
		out.ReviewReason = &r
	}
	reserved, spent := c.ReservedMinor, c.SpentMinor
	out.Reserved, out.Spent = &reserved, &spent
	return out
}

func (h *Handlers) ListAdvertisers(ctx context.Context, req ListAdvertisersRequestObject) (ListAdvertisersResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	kyb := ""
	if req.Params.KybStatus != nil {
		kyb = string(*req.Params.KybStatus)
	}
	page, err := h.S.Ads.Advertisers(ctx, kyb, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	items := make([]Advertiser, len(page.Items))
	for i, a := range page.Items {
		items[i] = advertiserOut(a)
	}
	return ListAdvertisers200JSONResponse{Items: items, NextCursor: page.NextCursor}, nil
}

func (h *Handlers) CreateAdvertiser(ctx context.Context, req CreateAdvertiserRequestObject) (CreateAdvertiserResponseObject, error) {
	b := req.Body
	in := ads.NewAdvertiser{Name: b.Name, Category: string(b.Category), Country: b.Country, AccountID: b.AccountId}
	if b.LicenceNumber != nil {
		in.LicenceNumber = *b.LicenceNumber
	}
	a, err := h.S.Ads.CreateAdvertiser(ctx, in)
	if err != nil {
		return nil, err
	}
	return CreateAdvertiser201JSONResponse(advertiserOut(a)), nil
}

func (h *Handlers) GetAdvertiser(ctx context.Context, req GetAdvertiserRequestObject) (GetAdvertiserResponseObject, error) {
	a, err := h.S.Ads.Advertiser(ctx, req.AdvertiserId)
	if err != nil {
		return nil, err
	}
	return GetAdvertiser200JSONResponse(advertiserOut(a)), nil
}

func (h *Handlers) DecideAdvertiserKyb(ctx context.Context, req DecideAdvertiserKybRequestObject) (DecideAdvertiserKybResponseObject, error) {
	note := ""
	if req.Body.Note != nil {
		note = *req.Body.Note
	}
	a, err := h.S.Ads.DecideKYB(ctx, req.AdvertiserId, string(req.Body.Status), note)
	if err != nil {
		return nil, err
	}
	return DecideAdvertiserKyb200JSONResponse(advertiserOut(a)), nil
}

func (h *Handlers) ListCampaigns(ctx context.Context, req ListCampaignsRequestObject) (ListCampaignsResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	status := ""
	if req.Params.Status != nil {
		status = string(*req.Params.Status)
	}
	page, err := h.S.Ads.Campaigns(ctx, status, req.Params.AdvertiserId, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	items := make([]Campaign, len(page.Items))
	for i, c := range page.Items {
		items[i] = campaignOut(c)
	}
	return ListCampaigns200JSONResponse{Items: items, NextCursor: page.NextCursor}, nil
}

func (h *Handlers) CreateCampaign(ctx context.Context, req CreateCampaignRequestObject) (CreateCampaignResponseObject, error) {
	b := req.Body
	in := ads.NewCampaign{AdvertiserID: b.AdvertiserId, Name: b.Name, Format: string(b.Format), VideoID: b.VideoId, LandingURL: b.LandingUrl,
		Countries: b.Countries, Currency: b.Budget.Currency, BudgetMinor: b.Budget.MinorUnits, StartsOn: b.StartsOn.Time, EndsOn: b.EndsOn.Time}
	if b.MinAge != nil {
		in.MinAge = *b.MinAge
	}
	if b.ExcludedTags != nil {
		in.ExcludedTags = *b.ExcludedTags
	}
	c, err := h.S.Ads.CreateCampaign(ctx, in)
	if err != nil {
		return nil, err
	}
	return CreateCampaign201JSONResponse(campaignOut(c)), nil
}

func (h *Handlers) GetCampaign(ctx context.Context, req GetCampaignRequestObject) (GetCampaignResponseObject, error) {
	c, err := h.S.Ads.Campaign(ctx, req.CampaignId)
	if err != nil {
		return nil, err
	}
	return GetCampaign200JSONResponse(campaignOut(c)), nil
}

func (h *Handlers) ReviewCampaign(ctx context.Context, req ReviewCampaignRequestObject) (ReviewCampaignResponseObject, error) {
	r := ads.Review{Decision: string(req.Body.Decision)}
	if req.Body.Reason != nil {
		r.Reason = string(*req.Body.Reason)
	}
	if req.Body.Note != nil {
		r.Note = *req.Body.Note
	}
	c, err := h.S.Ads.ReviewCampaign(ctx, req.CampaignId, r)
	if err != nil {
		return nil, err
	}
	return ReviewCampaign200JSONResponse(campaignOut(c)), nil
}

func (h *Handlers) GetAdsStats(ctx context.Context, _ GetAdsStatsRequestObject) (GetAdsStatsResponseObject, error) {
	s, err := h.S.Ads.Stats(ctx, time.Now())
	if err != nil {
		return nil, err
	}
	out := GetAdsStats200JSONResponse{InReview: s.InReview, OldestInReviewAt: s.OldestInReview, Reviewed30d: s.Reviewed30d,
		Rejected30d: s.Rejected30d, KybPending: s.KYBPending, OldestKybPendingAt: s.OldestKYBPending, Running: s.Running}
	out.TopRejectReasons = make([]struct {
		Count  int64        `json:"count"`
		Reason RejectReason `json:"reason"`
	}, len(s.TopRejectReasons))
	for i, r := range s.TopRejectReasons {
		out.TopRejectReasons[i].Count = r.Count
		out.TopRejectReasons[i].Reason = RejectReason(r.Reason)
	}
	return out, nil
}
