package integration

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
)

// Advertiser self-service (ADR 0044).

func TestAdvertiserSelfService(t *testing.T) {
	biz := signedUp(t, withMFA(time.Minute))
	noMFA := biz
	noMFA.token = newUserToken(t, biz.ID)
	other := signedUp(t, withMFA(time.Minute))
	ops := newUser(t, withRoles(authz.RoleAds), withMFA(time.Minute))
	teen := signedUp(t, withMFA(time.Minute), func(c jwt.MapClaims) { c["birthdate"] = time.Now().AddDate(-15, 0, 0).Format(time.DateOnly) })

	expect(t, do(t, req{method: "GET", path: "/v1/ads/me", as: &biz}), 404)
	apply := map[string]any{"name": "Northwind Coffee", "category": "food", "country": "US"}
	expect(t, do(t, req{method: "POST", path: "/v1/ads/me", as: &noMFA, idem: uuid.NewString(), body: apply}), 403)
	expect(t, do(t, req{method: "POST", path: "/v1/ads/me", as: &teen, idem: uuid.NewString(), body: apply}), 422)
	expect(t, do(t, req{method: "POST", path: "/v1/ads/me", as: &biz, idem: uuid.NewString(),
		body: map[string]any{"name": "Lucky Spin", "category": "gambling", "country": "US"}}), 422)
	adv := call[api.Advertiser](t, req{method: "POST", path: "/v1/ads/me", as: &biz, idem: uuid.NewString(), body: apply}, 201)
	if adv.AccountId != biz.ID || adv.KybStatus != "pending" {
		t.Fatalf("advertiser = %+v", adv)
	}
	expect(t, do(t, req{method: "POST", path: "/v1/ads/me", as: &biz, idem: uuid.NewString(), body: apply}), 409)
	if got := call[api.Advertiser](t, req{method: "GET", path: "/v1/ads/me", as: &biz}, 200); got.Id != adv.Id {
		t.Fatalf("my advertiser = %+v", got)
	}

	// Campaigns: own published videos only; ads ops see them in review.
	mine, theirs := publishedVideo(t, &biz), publishedVideo(t, &other)
	body := campaignBody(uuid.Nil, mine)
	delete(body, "advertiser_id")
	c := call[api.Campaign](t, req{method: "POST", path: "/v1/ads/me/campaigns", as: &biz, idem: uuid.NewString(), body: body}, 201)
	if c.AdvertiserId != adv.Id || c.Status != "in_review" {
		t.Fatalf("campaign = %+v", c)
	}
	body["video_id"] = theirs
	expect(t, do(t, req{method: "POST", path: "/v1/ads/me/campaigns", as: &biz, idem: uuid.NewString(), body: body}), 422)
	body["advertiser_id"] = adv.Id
	expect(t, do(t, req{method: "POST", path: "/v1/ads/me/campaigns", as: &biz, idem: uuid.NewString(), body: body}), 400)
	expect(t, do(t, req{method: "POST", path: "/v1/ads/me/campaigns", as: &other, idem: uuid.NewString(), body: campaignBodyNoAdv(theirs)}), 404)
	page := call[api.CampaignPage](t, req{method: "GET", path: "/v1/ads/me/campaigns", as: &biz}, 200)
	if len(page.Items) != 1 || page.Items[0].Id != c.Id {
		t.Fatalf("my campaigns = %+v", page.Items)
	}
	if got := call[api.Campaign](t, req{method: "GET", path: "/v1/ads/campaigns/" + c.Id.String(), as: &ops}, 200); got.Status != "in_review" {
		t.Fatalf("ops view = %+v", got)
	}
	// Ordinary accounts still can't use the ads ops API.
	expect(t, do(t, req{method: "GET", path: "/v1/ads/campaigns/" + c.Id.String(), as: &biz}), 403)

	b := call[api.AdvertiserBilling](t, req{method: "GET", path: "/v1/ads/me/billing", as: &biz}, 200)
	if b.AdvertiserId != adv.Id {
		t.Fatalf("billing = %+v", b)
	}
	expect(t, do(t, req{method: "GET", path: "/v1/ads/me/billing", as: &other}), 404)

	// A rejected business can't submit more.
	adsCall[api.Advertiser](t, req{method: "POST", path: "/v1/ads/advertisers/" + adv.Id.String() + "/kyb", as: &ops, idem: uuid.NewString(),
		body: map[string]any{"status": "rejected", "note": "documents unreadable"}}, 200)
	body = campaignBodyNoAdv(mine)
	expect(t, do(t, req{method: "POST", path: "/v1/ads/me/campaigns", as: &biz, idem: uuid.NewString(), body: body}), 422)
}

func campaignBodyNoAdv(video uuid.UUID) map[string]any {
	b := campaignBody(uuid.Nil, video)
	delete(b, "advertiser_id")
	return b
}

// newUserToken signs a password-only token for an existing user id.
func newUserToken(t *testing.T, id uuid.UUID) string {
	t.Helper()
	c := jwt.MapClaims{
		"iss": issuer, "aud": "core-api", "sub": id.String(),
		"exp": time.Now().Add(10 * time.Minute).Unix(), "preferred_username": "u" + id.String()[:8], "name": "Test User",
		"acr": "password", "auth_time": time.Now().Add(-time.Hour).Unix(), "birthdate": "1990-05-17",
	}
	s, err := jwt.NewWithClaims(jwt.SigningMethodRS256, c).SignedString(signKey)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
