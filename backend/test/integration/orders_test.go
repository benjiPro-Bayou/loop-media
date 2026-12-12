package integration

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/payments"
	"github.com/benjipro-bayou/loop-media/backend/internal/shop"
)

var testAddress = map[string]any{"name": "Abebe Kebede", "phone": "+251911234567", "line1": "Bole Road, House 12", "city": "Addis Ababa", "country": "ET"}

func addToCart(t *testing.T, buyer *user, product uuid.UUID, n int) api.Cart {
	t.Helper()
	return shopCall[api.Cart](t, req{method: "PUT", path: "/v1/shop/cart/" + product.String(), as: buyer, body: map[string]any{"quantity": n}}, 200)
}

func checkout(t *testing.T, buyer, seller *user) api.Order {
	t.Helper()
	return shopCall[api.Order](t, req{method: "POST", path: "/v1/shop/orders", as: buyer, idem: uuid.NewString(),
		body: map[string]any{"seller_id": seller.ID, "address": testAddress}}, 201)
}

func orderPaid(t *testing.T, o api.Order) {
	t.Helper()
	if code := payWebhook(t, paidEvent("fake_"+o.Id.String(), o.Total.Currency, o.Total.MinorUnits), time.Now(), fakePay.Secret); code != 204 && code != 200 {
		t.Fatalf("webhook: %d", code)
	}
}

func getOrder(t *testing.T, as *user, id uuid.UUID) api.Order {
	t.Helper()
	return shopCall[api.Order](t, req{method: "GET", path: "/v1/shop/orders/" + id.String(), as: as}, 200)
}

func stockOf(t *testing.T, as *user, id uuid.UUID) int {
	t.Helper()
	return shopCall[api.Product](t, req{method: "GET", path: "/v1/shop/products/" + id.String(), as: as}, 200).Stock
}

func orderAction(t *testing.T, as *user, o api.Order, action string, body map[string]any, status int) api.Order {
	t.Helper()
	if body == nil {
		body = map[string]any{}
	}
	rq := req{method: "POST", path: "/v1/shop/orders/" + o.Id.String() + "/" + action, as: as, body: body}
	if status >= 300 {
		expect(t, do(t, rq), status)
		return o
	}
	return shopCall[api.Order](t, rq, status)
}

func TestOrderFromCartToReturn(t *testing.T) {
	mod := moderatorUser(t)
	seller := approvedSeller(t, &mod)
	p := liveProduct(t, &seller, &mod, "Leather wallet", 3)
	buyer := signedUp(t)

	cart := addToCart(t, &buyer, p.Id, 2)
	if len(cart.Items) != 1 || cart.Items[0].Quantity != 2 {
		t.Fatalf("cart: %+v", cart)
	}
	o := checkout(t, &buyer, &seller)
	if o.Status != api.OrderStatusPendingPayment || o.Total.MinorUnits != 500000 || o.Total.Currency != "ETB" || o.CheckoutUrl == nil || len(o.Items) != 1 || o.Items[0].ImageUrl == nil {
		t.Fatalf("order: %+v", o)
	}
	if n := stockOf(t, &buyer, p.Id); n != 1 {
		t.Fatalf("stock held: %d", n)
	}
	// The seller sees nothing until it is paid; shipping it is refused.
	orderAction(t, &seller, o, "shipment", map[string]any{"carrier": "EMS Ethiopia", "tracking_number": "EE123456789ET"}, 409)

	orderPaid(t, o)
	o = getOrder(t, &buyer, o.Id)
	if o.Status != api.OrderStatusPaid || o.CheckoutUrl != nil || o.PaidAt == nil {
		t.Fatalf("paid order: %+v", o)
	}
	if b := balance(t, payments.AccountShopEscrow, seller.ID, "ETB"); b != -500000 {
		t.Fatalf("escrow after payment: %d", b)
	}
	// The cart keeps its lines until the order is paid.
	if c := shopCall[api.Cart](t, req{method: "GET", path: "/v1/shop/cart", as: &buyer}, 200); len(c.Items) != 0 {
		t.Fatalf("cart after payment: %+v", c)
	}
	sold := shopCall[api.OrderPage](t, req{method: "GET", path: "/v1/shop/seller/orders?status=paid", as: &seller}, 200)
	if len(sold.Items) != 1 || sold.Items[0].Id != o.Id || sold.Items[0].Address.City != "Addis Ababa" {
		t.Fatalf("seller orders: %+v", sold)
	}
	// Strangers can't see it.
	stranger := signedUp(t)
	expect(t, do(t, req{method: "GET", path: "/v1/shop/orders/" + o.Id.String(), as: &stranger}), 404)
	// Only the seller ships.
	orderAction(t, &buyer, o, "shipment", map[string]any{"carrier": "EMS Ethiopia", "tracking_number": "EE123456789ET"}, 404)
	o = orderAction(t, &seller, o, "shipment", map[string]any{"carrier": "EMS Ethiopia", "tracking_number": "EE123456789ET"}, 200)
	if o.Status != api.OrderStatusShipped || o.TrackingNumber == nil || *o.TrackingNumber != "EE123456789ET" {
		t.Fatalf("shipped: %+v", o)
	}
	orderAction(t, &buyer, o, "cancel", nil, 409)
	o = orderAction(t, &buyer, o, "received", nil, 200)
	if o.Status != api.OrderStatusDelivered || o.DeliveredAt == nil {
		t.Fatalf("delivered: %+v", o)
	}

	o = orderAction(t, &buyer, o, "return", map[string]any{"reason": "damaged", "details": "The stitching came apart."}, 200)
	if o.Return == nil || o.Return.Status != api.ReturnStatusRequested {
		t.Fatalf("return: %+v", o.Return)
	}
	orderAction(t, &buyer, o, "return", map[string]any{"reason": "damaged"}, 409)
	o = orderAction(t, &seller, o, "return/decision", map[string]any{"decision": "approve", "note": "Send it back with the box."}, 200)
	orderAction(t, &seller, o, "return/received", nil, 409)
	o = orderAction(t, &buyer, o, "return/shipment", map[string]any{"carrier": "EMS Ethiopia", "tracking_number": "EE987654321ET"}, 200)
	o = orderAction(t, &seller, o, "return/received", nil, 200)
	if o.Status != api.OrderStatusRefunded || o.Return.Status != api.ReturnStatusRefunded {
		t.Fatalf("refunded: %+v", o)
	}
	if b := balance(t, payments.AccountShopEscrow, seller.ID, "ETB"); b != 0 {
		t.Fatalf("escrow after refund: %d", b)
	}
	mine := shopCall[api.OrderPage](t, req{method: "GET", path: "/v1/shop/orders", as: &buyer}, 200)
	if len(mine.Items) != 1 || mine.Items[0].Id != o.Id {
		t.Fatalf("buyer orders: %+v", mine)
	}
}

func TestCartRefusals(t *testing.T) {
	mod := moderatorUser(t)
	seller := approvedSeller(t, &mod)
	p := liveProduct(t, &seller, &mod, "Coffee cups", 1)
	buyer := signedUp(t)

	expectProblem(t, do(t, req{method: "PUT", path: "/v1/shop/cart/" + p.Id.String(), as: &seller, body: map[string]any{"quantity": 1}}), 422, "own-product")
	expectProblem(t, do(t, req{method: "PUT", path: "/v1/shop/cart/" + p.Id.String(), as: &buyer, body: map[string]any{"quantity": 2}}), 422, "out-of-stock")
	expectProblem(t, do(t, req{method: "POST", path: "/v1/shop/orders", as: &buyer, idem: uuid.NewString(),
		body: map[string]any{"seller_id": seller.ID, "address": testAddress}}), 422, "cart-empty")
	addToCart(t, &buyer, p.Id, 1)
	if c := addToCart(t, &buyer, p.Id, 0); len(c.Items) != 0 {
		t.Fatalf("quantity 0 should remove: %+v", c)
	}
	bad := map[string]any{"name": "", "phone": "1", "line1": "x", "city": "y", "country": "Ethiopia"}
	expect(t, do(t, req{method: "POST", path: "/v1/shop/orders", as: &buyer, idem: uuid.NewString(), body: map[string]any{"seller_id": seller.ID, "address": bad}}), 400)
}

func TestUnpaidOrderExpiresAndLatePaymentIsRefunded(t *testing.T) {
	mod := moderatorUser(t)
	seller := approvedSeller(t, &mod)
	p := liveProduct(t, &seller, &mod, "Woven basket", 2)
	buyer := signedUp(t)
	addToCart(t, &buyer, p.Id, 2)
	o := checkout(t, &buyer, &seller)
	if n := stockOf(t, &buyer, p.Id); n != 0 {
		t.Fatalf("stock held: %d", n)
	}
	if _, err := shop.ExpireUnpaid(context.Background(), pool, time.Now().Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	o = getOrder(t, &buyer, o.Id)
	if o.Status != api.OrderStatusCancelled {
		t.Fatalf("expired order: %+v", o)
	}
	if n := stockOf(t, &buyer, p.Id); n != 2 {
		t.Fatalf("stock back: %d", n)
	}
	// The money arrives anyway: it goes straight back, the order stays cancelled.
	orderPaid(t, o)
	if o = getOrder(t, &buyer, o.Id); o.Status != api.OrderStatusCancelled {
		t.Fatalf("late payment: %+v", o)
	}
	if b := balance(t, payments.AccountShopEscrow, seller.ID, "ETB"); b != 0 {
		t.Fatalf("escrow after late payment: %d", b)
	}
}

func TestCancelPaidOrderRefundsAndRestocks(t *testing.T) {
	mod := moderatorUser(t)
	seller := approvedSeller(t, &mod)
	p := liveProduct(t, &seller, &mod, "Scarf", 5)
	buyer := signedUp(t)
	addToCart(t, &buyer, p.Id, 1)
	o := checkout(t, &buyer, &seller)
	orderPaid(t, o)
	orderPaid(t, o) // the provider resending the result changes nothing
	o = orderAction(t, &seller, o, "cancel", map[string]any{"reason": "Out of this colour"}, 200)
	if o.Status != api.OrderStatusCancelled || o.CancelReason == nil || *o.CancelReason != "Out of this colour" {
		t.Fatalf("cancelled: %+v", o)
	}
	if n := stockOf(t, &buyer, p.Id); n != 5 {
		t.Fatalf("stock back: %d", n)
	}
	if b := balance(t, payments.AccountShopEscrow, seller.ID, "ETB"); b != 0 {
		t.Fatalf("escrow: %d", b)
	}
}

func TestAutoDeliver(t *testing.T) {
	mod := moderatorUser(t)
	seller := approvedSeller(t, &mod)
	p := liveProduct(t, &seller, &mod, "Notebook", 5)
	buyer := signedUp(t)
	addToCart(t, &buyer, p.Id, 1)
	o := checkout(t, &buyer, &seller)
	orderPaid(t, o)
	orderAction(t, &seller, o, "shipment", map[string]any{"carrier": "DHL", "tracking_number": "JD0146000"}, 200)
	if _, err := shop.AutoDeliver(context.Background(), pool, time.Now().Add(shop.AutoDeliverAfter+time.Hour)); err != nil {
		t.Fatal(err)
	}
	if o = getOrder(t, &buyer, o.Id); o.Status != api.OrderStatusDelivered {
		t.Fatalf("auto delivered: %+v", o)
	}
}

func expectProblem(t *testing.T, r response, status int, kind string) {
	t.Helper()
	expect(t, r, status)
	if p := r.problem(t); !strings.HasSuffix(p.Type, "/"+kind) {
		t.Fatalf("problem type %q, want %s", p.Type, kind)
	}
}

func TestSettlementPaysSellerLessCommission(t *testing.T) {
	mod := moderatorUser(t)
	seller := approvedSeller(t, &mod)
	p := liveProduct(t, &seller, &mod, "Clay pot", 5)
	buyer := signedUp(t)
	addToCart(t, &buyer, p.Id, 1)
	o := checkout(t, &buyer, &seller)
	orderPaid(t, o)
	orderAction(t, &seller, o, "shipment", map[string]any{"carrier": "DHL", "tracking_number": "JD0146001"}, 200)
	orderAction(t, &buyer, o, "received", nil, 200)

	// Still inside the return window: nothing moves.
	if _, err := shop.Settle(context.Background(), pool, time.Now()); err != nil {
		t.Fatal(err)
	}
	if o = getOrder(t, &seller, o.Id); o.Status != api.OrderStatusDelivered || o.Payout != nil {
		t.Fatalf("settled too early: %+v", o)
	}
	before := balance(t, payments.AccountPayeeLiability, seller.ID, "ETB")
	if _, err := shop.Settle(context.Background(), pool, time.Now().Add(shop.ReturnWindow+time.Hour)); err != nil {
		t.Fatal(err)
	}
	o = getOrder(t, &seller, o.Id)
	if o.Status != api.OrderStatusCompleted || o.Commission == nil || o.Commission.MinorUnits != 12500 || o.Payout == nil || o.Payout.MinorUnits != 237500 {
		t.Fatalf("settled order: %+v", o)
	}
	if got := balance(t, payments.AccountPayeeLiability, seller.ID, "ETB") - before; got != -237500 {
		t.Fatalf("seller payee liability moved %d", got)
	}
	if b := balance(t, payments.AccountShopEscrow, seller.ID, "ETB"); b != 0 {
		t.Fatalf("escrow after settlement: %d", b)
	}
	// Too late to return now.
	orderAction(t, &buyer, o, "return", map[string]any{"reason": "changed_mind"}, 409)
}

func TestOpenReturnHoldsSettlement(t *testing.T) {
	mod := moderatorUser(t)
	seller := approvedSeller(t, &mod)
	p := liveProduct(t, &seller, &mod, "Lamp", 5)
	buyer := signedUp(t)
	addToCart(t, &buyer, p.Id, 1)
	o := checkout(t, &buyer, &seller)
	orderPaid(t, o)
	orderAction(t, &seller, o, "shipment", map[string]any{"carrier": "DHL", "tracking_number": "JD0146002"}, 200)
	orderAction(t, &buyer, o, "received", nil, 200)
	orderAction(t, &buyer, o, "return", map[string]any{"reason": "not_as_described"}, 200)
	if _, err := shop.Settle(context.Background(), pool, time.Now().Add(shop.ReturnWindow+time.Hour)); err != nil {
		t.Fatal(err)
	}
	if o = getOrder(t, &seller, o.Id); o.Status != api.OrderStatusDelivered {
		t.Fatalf("an open return must hold settlement: %+v", o)
	}
	orderAction(t, &seller, o, "return/decision", map[string]any{"decision": "decline", "note": "Matches the photos."}, 200)
	if _, err := shop.Settle(context.Background(), pool, time.Now().Add(shop.ReturnWindow+time.Hour)); err != nil {
		t.Fatal(err)
	}
	if o = getOrder(t, &seller, o.Id); o.Status != api.OrderStatusCompleted {
		t.Fatalf("declined return should settle: %+v", o)
	}
}

func TestPinnedProducts(t *testing.T) {
	mod := moderatorUser(t)
	seller := approvedSeller(t, &mod)
	p := liveProduct(t, &seller, &mod, "Coffee set", 5)
	video := publishedVideo(t, &seller)
	stream := liveStream(t, &seller)
	viewer := signedUp(t)
	videoPin := "/v1/shop/pins/videos/" + video.String()
	streamPin := "/v1/shop/pins/streams/" + stream.String()

	expect(t, do(t, req{method: "GET", path: videoPin, as: &viewer}), 404)
	pin := shopCall[api.ProductPin](t, req{method: "PUT", path: videoPin, as: &seller, body: map[string]any{"product_id": p.Id}}, 200)
	if pin.Product.Id != p.Id || pin.TargetType != api.PinTargetVideos {
		t.Fatalf("pin: %+v", pin)
	}
	if got := shopCall[api.ProductPin](t, req{method: "GET", path: videoPin, as: &viewer}, 200); got.Product.Id != p.Id {
		t.Fatalf("viewer sees: %+v", got)
	}
	shopCall[api.ProductPin](t, req{method: "PUT", path: streamPin, as: &seller, body: map[string]any{"product_id": p.Id}}, 200)
	if got := shopCall[api.ProductPin](t, req{method: "GET", path: streamPin, as: &viewer}, 200); got.TargetType != api.PinTargetStreams {
		t.Fatalf("stream pin: %+v", got)
	}

	// Only the creator pins, and only their own products on sale.
	expect(t, do(t, req{method: "PUT", path: videoPin, as: &viewer, body: map[string]any{"product_id": p.Id}}), 403)
	other := approvedSeller(t, &mod)
	theirs := liveProduct(t, &other, &mod, "Other mug", 1)
	expectProblem(t, do(t, req{method: "PUT", path: videoPin, as: &seller, body: map[string]any{"product_id": theirs.Id}}), 422, "pin-not-your-product")

	// A product taken off sale no longer shows as pinned.
	shopCall[api.Product](t, req{method: "POST", path: "/v1/shop/seller/products/" + p.Id.String() + "/archive", as: &seller}, 200)
	expect(t, do(t, req{method: "GET", path: videoPin, as: &viewer}), 404)
	expect(t, do(t, req{method: "DELETE", path: streamPin, as: &seller}), 204)
	expect(t, do(t, req{method: "GET", path: streamPin, as: &seller}), 404)
}
