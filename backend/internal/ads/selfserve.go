package ads

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// Advertiser self-service (ADR 0044): any Loop account, signed in with
// MFA, can apply to advertise with itself as the advertiser's account,
// create campaigns for its own published videos and see its billing. Ads
// ops still verify the business (KYB) and review every campaign; finance
// still records top-ups and credit lines.

// SelfService is the advertiser's own part of Service.
type SelfService interface {
	// MyAdvertiser is the caller's advertiser, or 404.
	MyAdvertiser(ctx context.Context) (Advertiser, error)
	// Apply makes the caller's account an advertiser, pending KYB.
	Apply(ctx context.Context, in NewAdvertiser) (Advertiser, error)
	// MyCampaigns lists the caller's campaigns, newest first.
	MyCampaigns(ctx context.Context, after *httpx.Cursor, limit int) (httpx.Page[Campaign], error)
	// CreateMyCampaign submits a campaign for review.
	CreateMyCampaign(ctx context.Context, in NewCampaign) (Campaign, error)
	// MyBilling is the caller's balance and credit per currency.
	MyBilling(ctx context.Context) (Billing, error)
}

// authorizeSelf: any signed-in account, with a recent MFA sign-in (money
// and business data).
func (s *service) authorizeSelf(ctx context.Context) (authz.Principal, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return p, err
	}
	return p, s.stepUp.Check(p)
}

func (s *service) mine(ctx context.Context) (authz.Principal, Advertiser, error) {
	p, err := s.authorizeSelf(ctx)
	if err != nil {
		return p, Advertiser{}, err
	}
	a, err := s.q.GetAdvertiserByAccount(ctx, p.UserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, Advertiser{}, httpx.NotFound("this account is not an advertiser yet")
	}
	if err != nil {
		return p, Advertiser{}, err
	}
	return p, toAdvertiser(a), nil
}

func (s *service) MyAdvertiser(ctx context.Context) (Advertiser, error) {
	_, a, err := s.mine(ctx)
	return a, err
}

func (s *service) Apply(ctx context.Context, in NewAdvertiser) (Advertiser, error) {
	p, err := s.authorizeSelf(ctx)
	if err != nil {
		return Advertiser{}, err
	}
	if age, ok := p.Age(time.Now()); !ok || age < 18 {
		return Advertiser{}, httpx.Unprocessable("advertiser-age", "Advertisers must be adults",
			"you must be 18 or older, with a birth date on your account, to advertise on Loop")
	}
	if _, err := s.users.Me(ctx); err != nil { // the profile must exist
		return Advertiser{}, err
	}
	in.AccountID = p.UserID
	return s.createAdvertiser(ctx, p.UserID, in)
}

func (s *service) MyCampaigns(ctx context.Context, after *httpx.Cursor, limit int) (httpx.Page[Campaign], error) {
	_, a, err := s.mine(ctx)
	if err != nil {
		return httpx.Page[Campaign]{}, err
	}
	return s.campaigns(ctx, "", &a.ID, after, limit)
}

func (s *service) CreateMyCampaign(ctx context.Context, in NewCampaign) (Campaign, error) {
	p, a, err := s.mine(ctx)
	if err != nil {
		return Campaign{}, err
	}
	if a.KYBStatus == KYBRejected {
		return Campaign{}, httpx.Unprocessable("advertiser-rejected", "Business not verified",
			"your business verification was rejected; contact Loop ads support")
	}
	in.AdvertiserID = a.ID
	return s.createCampaign(ctx, p.UserID, in)
}

func (s *service) MyBilling(ctx context.Context) (Billing, error) {
	_, a, err := s.mine(ctx)
	if err != nil {
		return Billing{}, err
	}
	return s.billing(ctx, a.ID)
}
