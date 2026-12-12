package integration

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
)

// fakeImages stands in for the media bucket.
type fakeImages struct {
	mu sync.Mutex
	m  map[string][]byte
}

func (f *fakeImages) Put(_ context.Context, key string, data []byte, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.m[key] = data
	return nil
}

func (f *fakeImages) Remove(_ context.Context, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.m, key)
	return nil
}

func (f *fakeImages) get(key string) []byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.m[key]
}

var shopImages = &fakeImages{m: map[string][]byte{}}

func moderatorUser(t *testing.T) user {
	return newUser(t, withRoles(authz.RoleModerator), withMFA(time.Minute))
}

func pngPhoto(t *testing.T) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 32, 24))
	for x := range 32 {
		img.Set(x, x%24, color.RGBA{R: 200, G: 120, B: 40, A: 255})
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func shopCall[T any](t *testing.T, rq req, status int) T {
	t.Helper()
	r := do(t, rq)
	expect(t, r, status)
	var v T
	r.json(t, &v)
	return v
}

// approvedSeller signs a user up as an approved ETB seller.
func approvedSeller(t *testing.T, mod *user) user {
	t.Helper()
	s := signedUp(t)
	shopCall[api.Seller](t, req{method: "PUT", path: "/v1/shop/seller", as: &s, body: map[string]any{"name": "Addis Leather", "country": "ET", "currency": "ETB"}}, 200)
	shopCall[api.Seller](t, req{method: "PUT", path: "/v1/admin/shop/sellers/" + s.ID.String() + "/decision", as: mod, body: map[string]any{"decision": "approve"}}, 200)
	return s
}

// liveProduct adds a product with a photo and gets it approved.
func liveProduct(t *testing.T, seller, mod *user, title string, stock int) api.Product {
	t.Helper()
	p := shopCall[api.Product](t, req{method: "POST", path: "/v1/shop/seller/products", as: seller, idem: uuid.NewString(), body: map[string]any{
		"title": title, "category": "fashion", "price": map[string]any{"currency": "ETB", "minor_units": 250000}, "stock": stock}}, 201)
	shopCall[api.Product](t, req{method: "POST", path: "/v1/shop/seller/products/" + p.Id.String() + "/images", as: seller, idem: uuid.NewString(),
		raw: pngPhoto(t), headers: map[string]string{"Content-Type": "image/png"}}, 201)
	shopCall[api.Product](t, req{method: "POST", path: "/v1/shop/seller/products/" + p.Id.String() + "/submit", as: seller}, 200)
	return shopCall[api.Product](t, req{method: "PUT", path: "/v1/admin/shop/products/" + p.Id.String() + "/decision", as: mod, body: map[string]any{"decision": "approve"}}, 200)
}

func catalogue(t *testing.T, as *user, query string) []api.Product {
	t.Helper()
	return shopCall[api.ProductPage](t, req{method: "GET", path: "/v1/shop/products" + query, as: as}, 200).Items
}

func has(ps []api.Product, id uuid.UUID) bool {
	for _, p := range ps {
		if p.Id == id {
			return true
		}
	}
	return false
}

func TestSellerOnboarding(t *testing.T) {
	seller, mod, buyer := signedUp(t), moderatorUser(t), signedUp(t)
	expect(t, do(t, req{method: "GET", path: "/v1/shop/seller", as: &seller}), 404)
	expect(t, do(t, req{method: "PUT", path: "/v1/shop/seller", as: &seller, body: map[string]any{"name": "Addis Leather", "country": "ET", "currency": "EUR"}}), 400)
	s := shopCall[api.Seller](t, req{method: "PUT", path: "/v1/shop/seller", as: &seller, body: map[string]any{"name": "Addis Leather", "country": "ET", "currency": "ETB"}}, 200)
	if s.Status != api.SellerStatusPending {
		t.Fatalf("seller = %+v", s)
	}
	// Not approved yet: no products.
	r := do(t, req{method: "POST", path: "/v1/shop/seller/products", as: &seller, idem: uuid.NewString(), body: map[string]any{
		"title": "Wallet", "category": "fashion", "price": map[string]any{"currency": "ETB", "minor_units": 100}}})
	expect(t, r, 422)

	// Only moderators with step-up see and decide applications.
	expect(t, do(t, req{method: "GET", path: "/v1/admin/shop/sellers", as: &buyer}), 403)
	page := shopCall[api.SellerPage](t, req{method: "GET", path: "/v1/admin/shop/sellers?status=pending&limit=100", as: &mod}, 200)
	found := false
	for _, it := range page.Items {
		found = found || it.UserId == seller.ID
	}
	if !found {
		t.Fatal("application not in the pending list")
	}
	expect(t, do(t, req{method: "PUT", path: "/v1/admin/shop/sellers/" + seller.ID.String() + "/decision", as: &mod, body: map[string]any{"decision": "reject"}}), 400)
	s = shopCall[api.Seller](t, req{method: "PUT", path: "/v1/admin/shop/sellers/" + seller.ID.String() + "/decision", as: &mod, body: map[string]any{"decision": "approve"}}, 200)
	if s.Status != api.SellerStatusApproved || auditCount(t, "shop.seller_approve", seller.ID) != 1 {
		t.Fatalf("approved = %+v", s)
	}
	// An approved seller can rename the shop but not change its currency.
	expect(t, do(t, req{method: "PUT", path: "/v1/shop/seller", as: &seller, body: map[string]any{"name": "Addis Leather Co", "country": "ET", "currency": "USD"}}), 422)
	s = shopCall[api.Seller](t, req{method: "PUT", path: "/v1/shop/seller", as: &seller, body: map[string]any{"name": "Addis Leather Co", "country": "ET", "currency": "ETB"}}, 200)
	if s.Name != "Addis Leather Co" || s.Status != api.SellerStatusApproved {
		t.Fatalf("renamed = %+v", s)
	}
}

func TestProductReviewAndCatalogue(t *testing.T) {
	mod, buyer := moderatorUser(t), signedUp(t)
	seller := approvedSeller(t, &mod)
	title := "Hand-stitched wallet " + uuid.NewString()[:8]

	// Wrong currency, then a draft.
	expect(t, do(t, req{method: "POST", path: "/v1/shop/seller/products", as: &seller, idem: uuid.NewString(), body: map[string]any{
		"title": title, "category": "fashion", "price": map[string]any{"currency": "USD", "minor_units": 1500}}}), 400)
	p := shopCall[api.Product](t, req{method: "POST", path: "/v1/shop/seller/products", as: &seller, idem: uuid.NewString(), body: map[string]any{
		"title": title, "category": "fashion", "sku": "AL-W-01", "price": map[string]any{"currency": "ETB", "minor_units": 250000}, "stock": 12}}, 201)
	if p.Status != api.ProductStatusDraft || p.SellerName != "Addis Leather" || p.Price.Currency != "ETB" {
		t.Fatalf("draft = %+v", p)
	}
	base := "/v1/shop/seller/products/" + p.Id.String()
	expect(t, do(t, req{method: "POST", path: base + "/submit", as: &seller}), 422) // no photo yet

	// Photos: garbage is refused; a PNG is stored as a JPEG.
	expect(t, do(t, req{method: "POST", path: base + "/images", as: &seller, idem: uuid.NewString(), raw: "not an image",
		headers: map[string]string{"Content-Type": "image/jpeg"}}), 400)
	p = shopCall[api.Product](t, req{method: "POST", path: base + "/images", as: &seller, idem: uuid.NewString(), raw: pngPhoto(t),
		headers: map[string]string{"Content-Type": "image/png"}}, 201)
	if len(p.Images) != 1 || !strings.HasSuffix(p.Images[0].Url, "/products/"+p.Id.String()+"/"+p.Images[0].Id.String()+".jpg") {
		t.Fatalf("images = %+v", p.Images)
	}
	if b := shopImages.get("products/" + p.Id.String() + "/" + p.Images[0].Id.String() + ".jpg"); !bytes.HasPrefix(b, []byte{0xFF, 0xD8}) {
		t.Fatal("stored photo is not a JPEG")
	}

	// In review: not in the Shop, invisible to buyers.
	p = shopCall[api.Product](t, req{method: "POST", path: base + "/submit", as: &seller}, 200)
	if p.Status != api.ProductStatusInReview {
		t.Fatalf("submitted = %+v", p)
	}
	expect(t, do(t, req{method: "GET", path: "/v1/shop/products/" + p.Id.String(), as: &buyer}), 404)
	if has(catalogue(t, &buyer, "?limit=100"), p.Id) {
		t.Fatal("product in review is in the Shop")
	}
	queue := shopCall[api.ProductPage](t, req{method: "GET", path: "/v1/admin/shop/products?limit=100", as: &mod}, 200)
	if !has(queue.Items, p.Id) {
		t.Fatal("product not in the review queue")
	}
	expect(t, do(t, req{method: "PUT", path: "/v1/admin/shop/products/" + p.Id.String() + "/decision", as: &mod, body: map[string]any{"decision": "reject"}}), 400)
	p = shopCall[api.Product](t, req{method: "PUT", path: "/v1/admin/shop/products/" + p.Id.String() + "/decision", as: &mod, body: map[string]any{"decision": "approve"}}, 200)
	if p.Status != api.ProductStatusLive || p.PublishedAt == nil {
		t.Fatalf("approved = %+v", p)
	}

	// On sale: search, category and seller filters.
	if !has(catalogue(t, &buyer, "?q="+title[len(title)-8:]), p.Id) || !has(catalogue(t, &buyer, "?category=fashion&limit=100"), p.Id) ||
		!has(catalogue(t, &buyer, "?seller_id="+seller.ID.String()), p.Id) || has(catalogue(t, &buyer, "?category=books&limit=100"), p.Id) {
		t.Fatal("catalogue filters")
	}
	shopCall[api.Product](t, req{method: "GET", path: "/v1/shop/products/" + p.Id.String(), as: &buyer}, 200)

	// Stock changes keep it on sale; a new title goes back to review.
	p = shopCall[api.Product](t, req{method: "PATCH", path: base, as: &seller, body: map[string]any{"stock": 3}}, 200)
	if p.Status != api.ProductStatusLive || p.Stock != 3 {
		t.Fatalf("restocked = %+v", p)
	}
	sum := shopCall[api.SellerSummary](t, req{method: "GET", path: "/v1/shop/seller/summary", as: &seller}, 200)
	if sum.Live != 1 || sum.NeedsAttention != 1 {
		t.Fatalf("summary = %+v", sum)
	}
	p = shopCall[api.Product](t, req{method: "PATCH", path: base, as: &seller, body: map[string]any{"title": title + " v2"}}, 200)
	if p.Status != api.ProductStatusInReview {
		t.Fatalf("retitled = %+v", p)
	}
	p = shopCall[api.Product](t, req{method: "PUT", path: "/v1/admin/shop/products/" + p.Id.String() + "/decision", as: &mod, body: map[string]any{"decision": "reject", "reason": "photo"}}, 200)
	if p.Status != api.ProductStatusRejected || p.RejectReason == nil || *p.RejectReason != "photo" || auditCount(t, "shop.product_reject", p.Id) != 1 {
		t.Fatalf("rejected = %+v", p)
	}
	// Other users can't see or change it.
	expect(t, do(t, req{method: "PATCH", path: base, as: &buyer, body: map[string]any{"stock": 1}}), 422)
}

func TestSuspendedSellerLeavesShop(t *testing.T) {
	mod, buyer := moderatorUser(t), signedUp(t)
	seller := approvedSeller(t, &mod)
	p := liveProduct(t, &seller, &mod, "Linen throw "+uuid.NewString()[:8], 10)
	if !has(catalogue(t, &buyer, "?seller_id="+seller.ID.String()), p.Id) {
		t.Fatal("product not on sale")
	}
	shopCall[api.Seller](t, req{method: "PUT", path: "/v1/admin/shop/sellers/" + seller.ID.String() + "/decision", as: &mod,
		body: map[string]any{"decision": "suspend", "note": "counterfeit goods"}}, 200)
	if has(catalogue(t, &buyer, "?seller_id="+seller.ID.String()), p.Id) {
		t.Fatal("suspended seller's product still on sale")
	}
	expect(t, do(t, req{method: "POST", path: "/v1/shop/seller/products", as: &seller, idem: uuid.NewString(), body: map[string]any{
		"title": "Another", "category": "home", "price": map[string]any{"currency": "ETB", "minor_units": 100}}}), 422)
}
