package integration

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/ads"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
)

// verifiedAdvertiser registers and verifies an advertiser for a new account.
func verifiedAdvertiser(t *testing.T, ops *user) (api.Advertiser, uuid.UUID) {
	t.Helper()
	brand := signedUp(t)
	video := publishedVideo(t, &brand)
	adv := adsCall[api.Advertiser](t, req{method: "POST", path: "/v1/ads/advertisers", as: ops, idem: uuid.NewString(),
		body: map[string]any{"name": "Billing Co", "category": "food", "country": "US", "account_id": brand.ID}}, 201)
	adsCall[api.Advertiser](t, req{method: "POST", path: "/v1/ads/advertisers/" + adv.Id.String() + "/kyb", as: ops, idem: uuid.NewString(),
		body: map[string]any{"status": "verified"}}, 200)
	return adv, video
}

// topUp records a bank transfer for an advertiser as a finance user.
func topUp(t *testing.T, fin *user, advertiser uuid.UUID, amount int64) {
	t.Helper()
	adsCall[api.TopUp](t, req{method: "POST", path: "/v1/ads/advertisers/" + advertiser.String() + "/top-ups", as: fin, idem: uuid.NewString(),
		body: map[string]any{"amount": map[string]any{"currency": "XTS", "minor_units": amount}, "bank_reference": "TRF-" + uuid.NewString()[:8]}}, 201)
}

func newFinance(t *testing.T) user {
	t.Helper()
	return newUser(t, withRoles(authz.RoleFinance), withMFA(time.Minute))
}

func billingIn(t *testing.T, as *user, advertiser uuid.UUID) api.CurrencyBilling {
	t.Helper()
	b := adsCall[api.AdvertiserBilling](t, req{method: "GET", path: "/v1/ads/advertisers/" + advertiser.String() + "/billing", as: as}, 200)
	for _, c := range b.Currencies {
		if c.Currency == "XTS" {
			return c
		}
	}
	return api.CurrencyBilling{Currency: "XTS"}
}

func TestAdsBilling(t *testing.T) {
	ops := newUser(t, withRoles(authz.RoleAds), withMFA(time.Minute))
	maker := newUser(t, withRoles(authz.RoleFinance), withMFA(time.Minute))
	checker := newUser(t, withRoles(authz.RoleFinance), withMFA(time.Minute))
	adv, video := verifiedAdvertiser(t, &ops)
	base := "/v1/ads/advertisers/" + adv.Id.String()

	// Only finance records money; ads ops can read it.
	expect(t, do(t, req{method: "POST", path: base + "/top-ups", as: &ops, idem: uuid.NewString(),
		body: map[string]any{"amount": map[string]any{"currency": "XTS", "minor_units": 1}, "bank_reference": "x"}}), 403)
	topUp(t, &maker, adv.Id, 30000)
	if b := billingIn(t, &ops, adv.Id); b.Funds != 30000 || b.Available != 30000 || b.CreditLimit != 0 || b.PendingCreditLimit != nil {
		t.Fatalf("after top-up = %+v", b)
	}

	// 30000 does not cover a 50000 budget.
	c := adsCall[api.Campaign](t, req{method: "POST", path: "/v1/ads/campaigns", as: &ops, idem: uuid.NewString(), body: campaignBody(adv.Id, video)}, 201)
	review := "/v1/ads/campaigns/" + c.Id.String() + "/review"
	res := do(t, req{method: "POST", path: review, as: &ops, idem: uuid.NewString(), body: map[string]any{"decision": "approve"}})
	expect(t, res, 422)

	// A credit line: one finance user sets it, another approves it.
	lim := map[string]any{"limit": map[string]any{"currency": "XTS", "minor_units": 20000}}
	r := adsCall[api.CreditLimitRequest](t, req{method: "POST", path: base + "/credit-limit-requests", as: &maker, idem: uuid.NewString(), body: lim}, 201)
	if r.Status != "pending" || r.Limit.MinorUnits != 20000 || r.ApprovedBy != nil {
		t.Fatalf("request = %+v", r)
	}
	expect(t, do(t, req{method: "POST", path: base + "/credit-limit-requests", as: &maker, idem: uuid.NewString(), body: lim}), 409)
	if b := billingIn(t, &maker, adv.Id); b.PendingCreditLimit == nil || b.PendingCreditLimit.Id != r.Id || b.CreditLimit != 0 {
		t.Fatalf("pending = %+v", b)
	}
	queue := adsCall[api.CreditLimitRequestPage](t, req{method: "GET", path: "/v1/ads/credit-limit-requests?limit=100", as: &checker}, 200)
	found := false
	for _, it := range queue.Items {
		found = found || it.Id == r.Id
	}
	if !found {
		t.Fatal("request missing from the approval queue")
	}
	approve := "/v1/ads/credit-limit-requests/" + r.Id.String() + "/approval"
	expect(t, do(t, req{method: "POST", path: approve, as: &maker, idem: uuid.NewString()}), 403)
	expect(t, do(t, req{method: "POST", path: approve, as: &ops, idem: uuid.NewString()}), 403)
	r = adsCall[api.CreditLimitRequest](t, req{method: "POST", path: approve, as: &checker, idem: uuid.NewString()}, 200)
	if r.Status != "approved" || r.ApprovedBy == nil || *r.ApprovedBy != checker.ID {
		t.Fatalf("approved = %+v", r)
	}
	expect(t, do(t, req{method: "POST", path: approve, as: &checker, idem: uuid.NewString()}), 409)
	if b := billingIn(t, &ops, adv.Id); b.CreditLimit != 20000 || b.Available != 50000 || b.PendingCreditLimit != nil {
		t.Fatalf("after approval = %+v", b)
	}

	// Approval reserves the whole budget, using the credit line.
	c = adsCall[api.Campaign](t, req{method: "POST", path: review, as: &ops, idem: uuid.NewString(), body: map[string]any{"decision": "approve"}}, 200)
	if c.Status != "approved" || c.Reserved == nil || *c.Reserved != 50000 {
		t.Fatalf("approved campaign = %+v", c)
	}
	if b := billingIn(t, &ops, adv.Id); b.Funds != -20000 || b.Reserved != 50000 || b.Available != 0 {
		t.Fatalf("after reserve = %+v", b)
	}
	// Pausing before the first day: nothing earned, everything returns.
	c = adsCall[api.Campaign](t, req{method: "POST", path: review, as: &ops, idem: uuid.NewString(), body: map[string]any{"decision": "pause"}}, 200)
	if *c.Reserved != 0 || *c.Spent != 0 {
		t.Fatalf("paused campaign = %+v", c)
	}
	if b := billingIn(t, &ops, adv.Id); b.Funds != 30000 || b.Reserved != 0 || b.Available != 50000 {
		t.Fatalf("after pause = %+v", b)
	}

	// A campaign past its last day is recognised in full by the settle job.
	c = adsCall[api.Campaign](t, req{method: "POST", path: review, as: &ops, idem: uuid.NewString(), body: map[string]any{"decision": "approve"}}, 200)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `UPDATE ads.campaigns SET starts_on = current_date - 20, ends_on = current_date - 2 WHERE id = $1`, c.Id); err != nil {
		t.Fatal(err)
	}
	if _, err := ads.SettleEnded(ctx, pool, time.Now()); err != nil {
		t.Fatal(err)
	}
	c = adsCall[api.Campaign](t, req{method: "GET", path: "/v1/ads/campaigns/" + c.Id.String(), as: &ops}, 200)
	if *c.Reserved != 0 || *c.Spent != 50000 {
		t.Fatalf("settled campaign = %+v", c)
	}
	if b := billingIn(t, &maker, adv.Id); b.Funds != -20000 || b.Spent != 50000 || b.Available != 0 {
		t.Fatalf("after settle = %+v", b)
	}

	// Credit lines are for verified advertisers only.
	other := signedUp(t)
	pending := adsCall[api.Advertiser](t, req{method: "POST", path: "/v1/ads/advertisers", as: &ops, idem: uuid.NewString(),
		body: map[string]any{"name": "Unverified", "category": "retail", "country": "US", "account_id": other.ID}}, 201)
	expect(t, do(t, req{method: "POST", path: "/v1/ads/advertisers/" + pending.Id.String() + "/credit-limit-requests", as: &maker,
		idem: uuid.NewString(), body: lim}), 422)

	// Every money step is in the audit log.
	admin := newUser(t, withRoles(authz.RoleAdmin), withMFA(time.Minute))
	log := adsCall[api.AuditEventPage](t, req{method: "GET", path: "/v1/admin/audit?subject_id=" + adv.Id.String() + "&limit=100", as: &admin}, 200)
	actions := map[string]bool{}
	for _, e := range log.Items {
		actions[e.Action] = true
	}
	for _, a := range []string{"advertiser.topped_up", "credit_limit.requested", "credit_limit.approved"} {
		if !actions[a] {
			t.Fatalf("audit for advertiser lacks %s: %v", a, actions)
		}
	}
}

func TestAdCategories(t *testing.T) {
	ops := newUser(t, withRoles(authz.RoleAds), withMFA(time.Minute))
	brand := signedUp(t)
	advertiser := func(category string, licence *string, status int) api.Advertiser {
		body := map[string]any{"name": "Cat " + category, "category": category, "country": "US", "account_id": brand.ID}
		if licence != nil {
			body["licence_number"] = *licence
		}
		return adsCall[api.Advertiser](t, req{method: "POST", path: "/v1/ads/advertisers", as: &ops, idem: uuid.NewString(), body: body}, status)
	}
	for _, banned := range []string{"gambling", "crypto", "weapons", "adult", "tobacco_vaping"} {
		advertiser(banned, nil, 422)
	}
	advertiser("financial", nil, 400)
	licence := " FCA-123456 "
	fin := advertiser("financial", &licence, 201)
	if fin.LicenceNumber != "FCA-123456" || fin.Category != "financial" {
		t.Fatalf("financial advertiser = %+v", fin)
	}

	// Alcohol: never to a country on the blocked list (SA in the harness).
	drinks := signedUp(t)
	video := publishedVideo(t, &drinks)
	adv := adsCall[api.Advertiser](t, req{method: "POST", path: "/v1/ads/advertisers", as: &ops, idem: uuid.NewString(),
		body: map[string]any{"name": "Brewery", "category": "alcohol", "country": "US", "account_id": drinks.ID}}, 201)
	if adv.LicenceNumber != "" {
		t.Fatalf("alcohol advertiser = %+v", adv)
	}
	body := campaignBody(adv.Id, video)
	body["countries"] = []string{"US", "SA"}
	expect(t, do(t, req{method: "POST", path: "/v1/ads/campaigns", as: &ops, idem: uuid.NewString(), body: body}), 422)
	body["countries"] = []string{"US"}
	adsCall[api.Campaign](t, req{method: "POST", path: "/v1/ads/campaigns", as: &ops, idem: uuid.NewString(), body: body}, 201)
}
