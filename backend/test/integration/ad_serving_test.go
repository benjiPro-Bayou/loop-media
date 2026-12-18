package integration

import (
	"context"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
)

func withCountry(c string) userOpt { return func(m jwt.MapClaims) { m["country"] = c } }

// TestAdServing covers the OQ-A2/OQ-A3 defaults (ADR 0019): one sponsored
// video after every 8, at most 3 a day per campaign and viewer, adults with
// a known country only, never next to a video with open reports or an
// excluded hashtag.
func TestAdServing(t *testing.T) {
	// Slot positions are checked against a known order: newest first.
	rankingOff.Store(true)
	defer rankingOff.Store(false)
	ops := newUser(t, withRoles(authz.RoleAds), withMFA(time.Minute))
	brand := signedUp(t)
	adVideo := publishedVideo(t, &brand)
	// Country "ZZ" keeps other tests' campaigns and viewers out.
	adv := adsCall[api.Advertiser](t, req{method: "POST", path: "/v1/ads/advertisers", as: &ops, idem: uuid.NewString(),
		body: map[string]any{"name": "Serving Co", "category": "food", "country": "US", "account_id": brand.ID}}, 201)
	adsCall[api.Advertiser](t, req{method: "POST", path: "/v1/ads/advertisers/" + adv.Id.String() + "/kyb", as: &ops, idem: uuid.NewString(),
		body: map[string]any{"status": "verified"}}, 200)
	body := campaignBody(adv.Id, adVideo)
	body["countries"] = []string{"ZZ"}
	body["starts_on"] = time.Now().UTC().AddDate(0, 0, -1).Format(time.DateOnly)
	body["ends_on"] = time.Now().UTC().AddDate(0, 0, 30).Format(time.DateOnly)
	body["excluded_tags"] = []string{"#NoAdsHere"}
	c := adsCall[api.Campaign](t, req{method: "POST", path: "/v1/ads/campaigns", as: &ops, idem: uuid.NewString(), body: body}, 201)
	if len(c.ExcludedTags) != 1 || c.ExcludedTags[0] != "noadshere" {
		t.Fatalf("excluded tags = %q", c.ExcludedTags)
	}
	fin := newFinance(t)
	topUp(t, &fin, adv.Id, 50000)
	adsCall[api.Campaign](t, req{method: "POST", path: "/v1/ads/campaigns/" + c.Id.String() + "/review", as: &ops, idem: uuid.NewString(),
		body: map[string]any{"decision": "approve"}}, 200)

	// 20 newest organic videos.
	creator := signedUp(t)
	base := time.Now().Add(time.Hour)
	organic := make([]uuid.UUID, 20)
	for i := range organic {
		tk := startUpload(t, &creator, 1000)
		publish(t, tk.VideoId, base.Add(-time.Duration(i)*time.Second))
		organic[i] = tk.VideoId
	}
	feed := func(u *user) []api.Video {
		return liveCall[api.VideoPage](t, req{method: "GET", path: "/v1/feed?limit=20", as: u}, 200).Items
	}
	sponsored := func(items []api.Video) []int {
		var at []int
		for i, v := range items {
			if v.Promotion != nil {
				if v.Id != adVideo || v.Promotion.CampaignId != c.Id || v.Promotion.AdvertiserName != "Serving Co" || v.Promotion.LandingUrl == "" {
					t.Fatalf("promotion = %+v", v)
				}
				at = append(at, i)
			}
		}
		return at
	}

	viewer := signedUp(t, withCountry("ZZ"))
	items := feed(&viewer)
	// One campaign fills one slot a page (a campaign is not repeated on a page).
	if at := sponsored(items); len(at) != 1 || at[0] != 8 || len(items) != 21 {
		t.Fatalf("sponsored at %v of %d", at, len(items))
	}
	for i, id := range organic[:8] {
		if items[i].Id != id {
			t.Fatalf("organic order changed at %d", i)
		}
	}
	// Daily cap: 3 per campaign and viewer.
	for range 2 {
		if at := sponsored(feed(&viewer)); len(at) != 1 {
			t.Fatalf("sponsored at %v, want 1", at)
		}
	}
	if at := sponsored(feed(&viewer)); len(at) != 0 {
		t.Fatalf("over the cap: %v", at)
	}
	// No ads for minors, unknown ages or countries, or other countries.
	for _, u := range []user{
		signedUp(t, withCountry("ZZ"), withBirthdate(time.Now().AddDate(-17, 0, 0).Format(time.DateOnly))),
		signedUp(t, withCountry("ZZ"), withBirthdate("")),
		signedUp(t),
		signedUp(t, withCountry("ZY")),
	} {
		if at := sponsored(feed(&u)); len(at) != 0 {
			t.Fatalf("ads for an ineligible viewer: %v", at)
		}
	}

	// Brand safety: an open report on a neighbour of the first slot, and an
	// excluded hashtag next to the second, leave both slots empty.
	reporter := signedUp(t)
	if r, _ := report(t, &reporter, map[string]any{"target_type": "video", "target_id": organic[7], "reason": "Spam or scams"}); r.Status != 201 {
		t.Fatalf("report = %d", r.Status)
	}
	other := signedUp(t, withCountry("ZZ"))
	if at := sponsored(feed(&other)); len(at) != 1 || at[0] != 16 {
		t.Fatalf("after report: sponsored at %v", at)
	}
	if _, err := pool.Exec(context.Background(), `UPDATE content.videos SET caption = 'fun #noadshere' WHERE id = $1`, organic[16]); err != nil {
		t.Fatal(err)
	}
	third := signedUp(t, withCountry("ZZ"))
	if at := sponsored(feed(&third)); len(at) != 0 {
		t.Fatalf("after excluded tag: sponsored at %v", at)
	}
}
