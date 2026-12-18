package integration

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
)

// campaignStart is a few days ahead, so a fresh campaign has not run yet.
var campaignStart = time.Now().UTC().AddDate(0, 0, 3).Format(time.DateOnly)

func campaignBody(advertiser, video uuid.UUID) map[string]any {
	return map[string]any{"advertiser_id": advertiser, "name": " Winter launch ", "format": "spark", "video_id": video,
		"landing_url": "https://shop.example/winter", "countries": []string{"US", "CA", "US"}, "min_age": 18,
		"budget": map[string]any{"currency": "XTS", "minor_units": 50000}, "starts_on": campaignStart,
		"ends_on": time.Now().UTC().AddDate(0, 0, 34).Format(time.DateOnly)}
}

func adsCall[T any](t *testing.T, r req, status int) T {
	t.Helper()
	res := do(t, r)
	expect(t, res, status)
	var out T
	if status < 300 {
		res.json(t, &out)
	}
	return out
}

func TestAdsReviewFlow(t *testing.T) {
	ops := newUser(t, withRoles(authz.RoleAds), withMFA(time.Minute))
	stale := newUser(t, withRoles(authz.RoleAds), withMFA(time.Hour))
	brand := signedUp(t)
	other := signedUp(t)
	video := publishedVideo(t, &brand)
	foreign := publishedVideo(t, &other)

	// Step-up is required even with the role.
	expect(t, do(t, req{method: "GET", path: "/v1/ads/stats", as: &stale}), 403)

	// Register the advertiser; the same account can't be registered twice.
	body := map[string]any{"name": "  Northwind ", "category": "food", "country": "US", "account_id": brand.ID}
	adv := adsCall[api.Advertiser](t, req{method: "POST", path: "/v1/ads/advertisers", as: &ops, idem: uuid.NewString(), body: body}, 201)
	if adv.Name != "Northwind" || adv.KybStatus != "pending" || adv.KybDecidedAt != nil {
		t.Fatalf("advertiser = %+v", adv)
	}
	expect(t, do(t, req{method: "POST", path: "/v1/ads/advertisers", as: &ops, idem: uuid.NewString(), body: body}), 409)
	expect(t, do(t, req{method: "POST", path: "/v1/ads/advertisers", as: &ops, idem: uuid.NewString(),
		body: map[string]any{"name": "Ghost", "category": "food", "country": "US", "account_id": uuid.New()}}), 422)
	pending := adsCall[api.AdvertiserPage](t, req{method: "GET", path: "/v1/ads/advertisers?kyb_status=pending&limit=100", as: &ops}, 200)
	if !containsAdvertiser(pending.Items, adv.Id) {
		t.Fatal("new advertiser missing from the pending KYB list")
	}

	// Only the advertiser's own published videos can be promoted; minors are never targeted.
	expect(t, do(t, req{method: "POST", path: "/v1/ads/campaigns", as: &ops, idem: uuid.NewString(), body: campaignBody(adv.Id, foreign)}), 422)
	young := campaignBody(adv.Id, video)
	young["min_age"] = 13
	expect(t, do(t, req{method: "POST", path: "/v1/ads/campaigns", as: &ops, idem: uuid.NewString(), body: young}), 400)
	backwards := campaignBody(adv.Id, video)
	backwards["ends_on"] = time.Now().UTC().AddDate(0, 0, 1).Format(time.DateOnly)
	expect(t, do(t, req{method: "POST", path: "/v1/ads/campaigns", as: &ops, idem: uuid.NewString(), body: backwards}), 400)

	c := adsCall[api.Campaign](t, req{method: "POST", path: "/v1/ads/campaigns", as: &ops, idem: uuid.NewString(), body: campaignBody(adv.Id, video)}, 201)
	if c.Status != "in_review" || c.Name != "Winter launch" || len(c.Countries) != 2 || c.Countries[0] != "CA" || c.Budget.MinorUnits != 50000 ||
		c.StartsOn.Format(time.DateOnly) != campaignStart || c.ReviewReason != nil {
		t.Fatalf("campaign = %+v", c)
	}
	queue := adsCall[api.CampaignPage](t, req{method: "GET", path: "/v1/ads/campaigns?status=in_review&advertiser_id=" + adv.Id.String(), as: &ops}, 200)
	if len(queue.Items) != 1 || queue.Items[0].Id != c.Id {
		t.Fatalf("review queue = %+v", queue.Items)
	}

	review := "/v1/ads/campaigns/" + c.Id.String() + "/review"
	// Approval waits for KYB; pausing something in review is not a thing.
	expect(t, do(t, req{method: "POST", path: review, as: &ops, idem: uuid.NewString(), body: map[string]any{"decision": "approve"}}), 422)
	expect(t, do(t, req{method: "POST", path: review, as: &ops, idem: uuid.NewString(), body: map[string]any{"decision": "pause"}}), 409)
	expect(t, do(t, req{method: "POST", path: review, as: &ops, idem: uuid.NewString(), body: map[string]any{"decision": "reject"}}), 400)

	adv = adsCall[api.Advertiser](t, req{method: "POST", path: "/v1/ads/advertisers/" + adv.Id.String() + "/kyb", as: &ops, idem: uuid.NewString(),
		body: map[string]any{"status": "verified", "note": "Registration checked."}}, 200)
	if adv.KybStatus != "verified" || adv.KybDecidedAt == nil {
		t.Fatalf("after KYB = %+v", adv)
	}
	// Approval reserves the budget from prepaid money (ADR 0019 "Billing and categories").
	fin := newFinance(t)
	topUp(t, &fin, adv.Id, 50000)
	c = adsCall[api.Campaign](t, req{method: "POST", path: review, as: &ops, idem: uuid.NewString(), body: map[string]any{"decision": "approve"}}, 200)
	if c.Status != "approved" || c.ReviewedAt == nil {
		t.Fatalf("approved = %+v", c)
	}
	if p := adsCall[api.Campaign](t, req{method: "POST", path: review, as: &ops, idem: uuid.NewString(), body: map[string]any{"decision": "pause"}}, 200); p.Status != "paused" {
		t.Fatalf("paused = %+v", p)
	}
	c = adsCall[api.Campaign](t, req{method: "POST", path: review, as: &ops, idem: uuid.NewString(),
		body: map[string]any{"decision": "reject", "reason": "misleading_claims", "note": "Health claim."}}, 200)
	if c.Status != "rejected" || c.ReviewReason == nil || *c.ReviewReason != "misleading_claims" {
		t.Fatalf("rejected = %+v", c)
	}
	// Rejected is final.
	expect(t, do(t, req{method: "POST", path: review, as: &ops, idem: uuid.NewString(), body: map[string]any{"decision": "approve"}}), 409)
	got := adsCall[api.Campaign](t, req{method: "GET", path: "/v1/ads/campaigns/" + c.Id.String(), as: &ops}, 200)
	if got.Status != "rejected" {
		t.Fatalf("get = %+v", got)
	}

	st := adsCall[api.AdsStats](t, req{method: "GET", path: "/v1/ads/stats", as: &ops}, 200)
	if st.Rejected30d < 1 || len(st.TopRejectReasons) == 0 {
		t.Fatalf("stats = %+v", st)
	}

	// Every decision is in the audit log.
	admin := newUser(t, withRoles(authz.RoleAdmin), withMFA(time.Minute))
	log := adsCall[api.AuditEventPage](t, req{method: "GET", path: "/v1/admin/audit?subject_id=" + c.Id.String() + "&limit=100", as: &admin}, 200)
	if len(log.Items) != 4 { // created, approved, paused, rejected; refusals change nothing
		t.Fatalf("audit for campaign = %d events", len(log.Items))
	}
}

func containsAdvertiser(items []api.Advertiser, id uuid.UUID) bool {
	for _, a := range items {
		if a.Id == id {
			return true
		}
	}
	return false
}
