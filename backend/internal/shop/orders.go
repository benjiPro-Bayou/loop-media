package shop

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/payments"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/db"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
	"github.com/benjipro-bayou/loop-media/backend/internal/shop/store"
)

// Order statuses (ADR 0038).
const (
	OrderPendingPayment = "pending_payment"
	OrderPaid           = "paid"
	OrderShipped        = "shipped"
	OrderDelivered      = "delivered"
	OrderCompleted      = "completed"
	OrderCancelled      = "cancelled"
	OrderRefunded       = "refunded"
)

// Return statuses.
const (
	ReturnRequested   = "requested"
	ReturnApproved    = "approved"
	ReturnDeclined    = "declined"
	ReturnShippedBack = "shipped_back"
	ReturnRefunded    = "refunded"
)

// Shop timings and limits (ADR 0038, ADR 0039 defaults).
const (
	// CheckoutWindow is how long an unpaid order holds its stock.
	CheckoutWindow = time.Hour
	// AutoDeliverAfter: a shipped order the buyer never confirms counts as
	// delivered after this long.
	AutoDeliverAfter = 14 * 24 * time.Hour
	// ReturnWindow is how long after delivery a buyer may ask to return,
	// and how long the money waits before the seller is paid.
	ReturnWindow = 7 * 24 * time.Hour
	// CommissionPercent is Loop's commission on a completed order.
	CommissionPercent = 5
	// MaxCartQuantity is the most of one product in a cart.
	MaxCartQuantity = 99
)

// ReturnReasons a buyer can give.
var ReturnReasons = []string{"damaged", "not_as_described", "wrong_item", "changed_mind", "other"}

// Payment event types, the same names the coins providers use.
const (
	PaymentCompleted = "checkout.completed"
	PaymentFailed    = "checkout.failed"
	PaymentRefunded  = "charge.refunded"
	PaymentDisputed  = "charge.disputed"
)

// Payments is the payment provider as the shop needs it: a hosted
// checkout for an order and refunds. core-api adapts the coins provider.
type Payments interface {
	Name() string
	Checkout(ctx context.Context, order, buyer uuid.UUID, currency string, amountMinor int64) (ref, url string, err error)
	Refund(ctx context.Context, ref, currency string, amountMinor int64) error
}

// PaymentEvent is a verified provider webhook about an order's checkout.
type PaymentEvent struct {
	ID, Type, Ref, Currency, Reason string
	AmountMinor                     int64
}

// Address is where an order ships. Only the buyer and the seller see it.
type Address struct {
	Name       string `json:"name"`
	Phone      string `json:"phone"`
	Line1      string `json:"line1"`
	Line2      string `json:"line2,omitempty"`
	City       string `json:"city"`
	Region     string `json:"region,omitempty"`
	PostalCode string `json:"postal_code,omitempty"`
	Country    string `json:"country"`
}

// CartLine is a product in the caller's cart.
type CartLine struct {
	Product  Product
	Quantity int
}

// OrderItem is one product line of an order, as bought.
type OrderItem struct {
	ProductID  uuid.UUID
	Title      string
	Image      uuid.UUID // uuid.Nil: no photo
	PriceMinor int64
	Quantity   int
}

// Return is a buyer's return request on an order.
type Return struct {
	Status, Reason, Details, SellerNote, Carrier, TrackingNumber string
	CreatedAt, UpdatedAt                                         time.Time
}

// Order is one seller's items bought in one checkout.
type Order struct {
	ID, BuyerID, SellerID uuid.UUID
	SellerName            string
	Status                string
	Currency              string
	TotalMinor            int64
	Address               Address
	CheckoutURL           string
	// CommissionMinor and PayoutMinor are set once the seller is paid.
	CommissionMinor, PayoutMinor *int64
	Carrier                      string
	TrackingNumber               string
	CancelReason                 string
	Items                        []OrderItem
	Return                       *Return
	CreatedAt                    time.Time
	PaidAt, ShippedAt            *time.Time
	DeliveredAt, ClosedAt        *time.Time
}

// Orders is the shop's buying and selling API.
type Orders interface {
	// Cart is the caller's cart, newest first.
	Cart(ctx context.Context) ([]CartLine, error)
	// SetCartItem sets a product's quantity in the cart; 0 removes it.
	SetCartItem(ctx context.Context, product uuid.UUID, quantity int) ([]CartLine, error)
	// Checkout turns the caller's cart lines from one seller into an
	// order, holds the stock, and starts the provider's checkout.
	Checkout(ctx context.Context, seller uuid.UUID, a Address) (Order, error)
	// BuyerOrders lists the caller's orders, newest first.
	BuyerOrders(ctx context.Context, after *httpx.Cursor, limit int) (httpx.Page[Order], error)
	// Order is one order, for its buyer or seller.
	Order(ctx context.Context, id uuid.UUID) (Order, error)
	// CancelOrder cancels an order not yet shipped: the buyer before or
	// after paying, the seller once paid. A paid order is refunded.
	CancelOrder(ctx context.Context, id uuid.UUID, reason string) (Order, error)
	// ConfirmDelivery is the buyer saying a shipped order arrived.
	ConfirmDelivery(ctx context.Context, id uuid.UUID) (Order, error)
	// RequestReturn asks the seller to take a delivered order back.
	RequestReturn(ctx context.Context, id uuid.UUID, reason, details string) (Order, error)
	// ReturnShipped is the buyer sending an approved return back.
	ReturnShipped(ctx context.Context, id uuid.UUID, carrier, tracking string) (Order, error)

	// SellerOrders lists orders for the caller's shop (paid and later).
	SellerOrders(ctx context.Context, status string, after *httpx.Cursor, limit int) (httpx.Page[Order], error)
	// ShipOrder records the carrier and tracking number of a paid order.
	ShipOrder(ctx context.Context, id uuid.UUID, carrier, tracking string) (Order, error)
	// DecideReturn approves or declines a return request.
	DecideReturn(ctx context.Context, id uuid.UUID, approve bool, note string) (Order, error)
	// ReturnReceived is the seller confirming the item came back: the
	// buyer is refunded.
	ReturnReceived(ctx context.Context, id uuid.UUID) (Order, error)

	// HandlePayment applies a provider webhook about an order. Replays
	// change nothing.
	HandlePayment(ctx context.Context, provider string, e PaymentEvent) error
}

// ErrUnknownCheckout: the webhook is not about an order.
var ErrUnknownCheckout = errors.New("shop: no order for this checkout")

func toOrder(r store.ShopOrder) Order {
	o := Order{ID: r.ID, BuyerID: r.BuyerID, SellerID: r.SellerID, Status: r.Status, Currency: strings.TrimSpace(r.Currency), TotalMinor: r.TotalMinor,
		CreatedAt: r.CreatedAt, PaidAt: r.PaidAt, ShippedAt: r.ShippedAt, DeliveredAt: r.DeliveredAt, ClosedAt: r.ClosedAt, Items: []OrderItem{},
		CommissionMinor: int8Ptr(r.CommissionMinor), PayoutMinor: int8Ptr(r.PayoutMinor)}
	_ = json.Unmarshal(r.Address, &o.Address)
	for dst, src := range map[*string]*string{&o.CheckoutURL: r.CheckoutUrl, &o.Carrier: r.Carrier, &o.TrackingNumber: r.TrackingNumber, &o.CancelReason: r.CancelReason} {
		if src != nil {
			*dst = *src
		}
	}
	if r.Status != OrderPendingPayment {
		o.CheckoutURL = ""
	}
	return o
}

func int8Ptr(v pgtype.Int8) *int64 {
	if !v.Valid {
		return nil
	}
	return &v.Int64
}

// load fills an order's items, return and seller name.
func (s *service) load(ctx context.Context, q *store.Queries, r store.ShopOrder) (Order, error) {
	o := toOrder(r)
	items, err := q.ListOrderItems(ctx, r.ID)
	if err != nil {
		return o, err
	}
	for _, it := range items {
		oi := OrderItem{ProductID: it.ProductID, Title: it.Title, PriceMinor: it.PriceMinor, Quantity: int(it.Quantity)}
		if it.Image.Valid {
			oi.Image = it.Image.UUID
		}
		o.Items = append(o.Items, oi)
	}
	ret, err := q.GetReturn(ctx, r.ID)
	if err == nil {
		o.Return = &Return{Status: ret.Status, Reason: ret.Reason, Details: ret.Details, CreatedAt: ret.CreatedAt, UpdatedAt: ret.UpdatedAt}
		for dst, src := range map[*string]*string{&o.Return.SellerNote: ret.SellerNote, &o.Return.Carrier: ret.Carrier, &o.Return.TrackingNumber: ret.TrackingNumber} {
			if src != nil {
				*dst = *src
			}
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return o, err
	}
	sl, err := q.GetSeller(ctx, r.SellerID)
	if err != nil {
		return o, err
	}
	o.SellerName = sl.Name
	return o, nil
}

func (s *service) cart(ctx context.Context, user uuid.UUID) ([]CartLine, error) {
	rows, err := s.q.ListCart(ctx, user)
	if err != nil {
		return nil, err
	}
	out := make([]CartLine, len(rows))
	ps := make([]Product, len(rows))
	for i, r := range rows {
		ps[i] = toProduct(r.ShopProduct)
	}
	if err := s.withSellerNames(ctx, ps); err != nil {
		return nil, err
	}
	for i, r := range rows {
		out[i] = CartLine{Product: ps[i], Quantity: int(r.Quantity)}
	}
	return out, nil
}

func (s *service) Cart(ctx context.Context) ([]CartLine, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	return s.cart(ctx, p.UserID)
}

func (s *service) SetCartItem(ctx context.Context, product uuid.UUID, quantity int) ([]CartLine, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	if quantity < 0 || quantity > MaxCartQuantity {
		return nil, httpx.Validation("", httpx.FieldError{Field: "quantity", Message: "must be 0 to 99"})
	}
	if quantity == 0 {
		if err := s.q.RemoveCartItem(ctx, store.RemoveCartItemParams{UserID: p.UserID, ProductID: product}); err != nil {
			return nil, err
		}
		return s.cart(ctx, p.UserID)
	}
	pr, err := s.Product(ctx, product)
	if err != nil {
		return nil, err
	}
	switch {
	case pr.SellerID == p.UserID:
		return nil, httpx.Unprocessable("own-product", "That's your product", "you can't buy from your own shop")
	case pr.Status != ProductLive:
		return nil, httpx.Unprocessable("product-unavailable", "Not on sale", "this product is not on sale")
	case pr.Stock < quantity:
		return nil, httpx.Unprocessable("out-of-stock", "Not enough in stock", "only "+strconv.Itoa(pr.Stock)+" left")
	}
	if err := s.q.SetCartItem(ctx, store.SetCartItemParams{UserID: p.UserID, ProductID: product, Quantity: int32(quantity)}); err != nil { // #nosec G115 -- 1 to 99
		return nil, err
	}
	return s.cart(ctx, p.UserID)
}

func validAddress(a Address) error {
	var fields []httpx.FieldError
	req := func(field, v string, max int) {
		if n := len([]rune(strings.TrimSpace(v))); n < 1 || n > max {
			fields = append(fields, httpx.FieldError{Field: "address." + field, Message: "is required, at most " + strconv.Itoa(max) + " characters"})
		}
	}
	opt := func(field, v string, max int) {
		if len([]rune(v)) > max {
			fields = append(fields, httpx.FieldError{Field: "address." + field, Message: "must be at most " + strconv.Itoa(max) + " characters"})
		}
	}
	req("name", a.Name, 100)
	req("phone", a.Phone, 30)
	req("line1", a.Line1, 200)
	opt("line2", a.Line2, 200)
	req("city", a.City, 100)
	opt("region", a.Region, 100)
	opt("postal_code", a.PostalCode, 20)
	if !countryCode.MatchString(a.Country) {
		fields = append(fields, httpx.FieldError{Field: "address.country", Message: "must be an ISO 3166 alpha-2 code"})
	}
	if len(fields) > 0 {
		return httpx.Validation("", fields...)
	}
	return nil
}

func (s *service) Checkout(ctx context.Context, seller uuid.UUID, a Address) (Order, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return Order{}, err
	}
	if err := validAddress(a); err != nil {
		return Order{}, err
	}
	if s.payments == nil {
		return Order{}, httpx.Unprocessable("shop-payments-unavailable", "Checkout unavailable", "this server has no payment provider configured")
	}
	addr, err := json.Marshal(a)
	if err != nil {
		return Order{}, err
	}
	var row store.ShopOrder
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		sl, err := q.GetSeller(ctx, seller)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && (sl.Status != SellerApproved || sl.Away)) {
			return httpx.Unprocessable("seller-unavailable", "Shop closed", "this shop is not selling right now")
		} else if err != nil {
			return err
		}
		lines, err := q.CartForSellerForUpdate(ctx, store.CartForSellerForUpdateParams{UserID: p.UserID, SellerID: seller})
		if err != nil {
			return err
		}
		if len(lines) == 0 {
			return httpx.Unprocessable("cart-empty", "Nothing to buy", "your cart has nothing from this shop")
		}
		var total int64
		for _, l := range lines {
			pr := l.ShopProduct
			if pr.Status != ProductLive {
				return httpx.Unprocessable("product-unavailable", "Not on sale", "“"+pr.Title+"” is no longer on sale; remove it from your cart")
			}
			if pr.Stock < l.Quantity {
				return httpx.Unprocessable("out-of-stock", "Not enough in stock", "only "+strconv.Itoa(int(pr.Stock))+" of “"+pr.Title+"” left")
			}
			total += pr.PriceMinor * int64(l.Quantity)
		}
		row, err = q.InsertOrder(ctx, store.InsertOrderParams{ID: uuid.New(), BuyerID: p.UserID, SellerID: seller, Currency: sl.Currency, TotalMinor: total,
			Address: addr, Provider: s.payments.Name()})
		if err != nil {
			return err
		}
		for _, l := range lines {
			pr := l.ShopProduct
			if n, err := q.TakeStock(ctx, store.TakeStockParams{ID: pr.ID, Quantity: l.Quantity}); err != nil || n == 0 {
				if err == nil {
					err = httpx.Unprocessable("out-of-stock", "Not enough in stock", "“"+pr.Title+"” just sold out")
				}
				return err
			}
			img := uuid.NullUUID{}
			if len(pr.Images) > 0 {
				img = uuid.NullUUID{UUID: pr.Images[0], Valid: true}
			}
			if err := q.InsertOrderItem(ctx, store.InsertOrderItemParams{OrderID: row.ID, ProductID: pr.ID, Title: pr.Title, Image: img,
				PriceMinor: pr.PriceMinor, Quantity: l.Quantity}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return Order{}, err
	}
	ref, url, err := s.payments.Checkout(ctx, row.ID, p.UserID, strings.TrimSpace(row.Currency), row.TotalMinor)
	if err != nil {
		slog.ErrorContext(ctx, "shop: checkout failed", "order", row.ID, "err", err)
		if cerr := s.cancelUnpaid(ctx, row.ID, "checkout_failed"); cerr != nil {
			slog.ErrorContext(ctx, "shop: could not release the order's stock", "order", row.ID, "err", cerr)
		}
		return Order{}, httpx.Unavailable("payment-provider", "Payment provider unavailable", "the payment provider did not answer; try again")
	}
	var u *string
	if url != "" {
		u = &url
	}
	row, err = s.q.SetOrderCheckout(ctx, store.SetOrderCheckoutParams{ID: row.ID, ProviderRef: &ref, CheckoutUrl: u})
	if err != nil {
		return Order{}, err
	}
	return s.load(ctx, s.q, row)
}

// cancelUnpaid cancels an order still waiting for payment and puts its
// stock back.
func (s *service) cancelUnpaid(ctx context.Context, id uuid.UUID, reason string) error {
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		r, err := q.GetOrderForUpdate(ctx, id)
		if err != nil || r.Status != OrderPendingPayment {
			return err
		}
		return closeUnpaidTx(ctx, q, r, reason)
	})
}

func closeUnpaidTx(ctx context.Context, q *store.Queries, r store.ShopOrder, reason string) error {
	if err := restock(ctx, q, r.ID); err != nil {
		return err
	}
	_, err := q.UpdateOrderStatus(ctx, store.UpdateOrderStatusParams{ID: r.ID, Status: OrderCancelled, CancelReason: &reason})
	return err
}

func restock(ctx context.Context, q *store.Queries, order uuid.UUID) error {
	items, err := q.ListOrderItems(ctx, order)
	if err != nil {
		return err
	}
	for _, it := range items {
		if err := q.ReturnStock(ctx, store.ReturnStockParams{ID: it.ProductID, Quantity: it.Quantity}); err != nil {
			return err
		}
	}
	return nil
}

// ExpireUnpaid cancels orders not paid within the checkout window and
// releases their stock. core-api runs it every hour.
func ExpireUnpaid(ctx context.Context, pool *pgxpool.Pool, now time.Time) (int, error) {
	q := store.New(pool)
	ids, err := q.StaleOrders(ctx, now.Add(-CheckoutWindow))
	if err != nil {
		return 0, err
	}
	for i, id := range ids {
		err := db.InTx(ctx, pool, func(tx pgx.Tx) error {
			qt := q.WithTx(tx)
			r, err := qt.GetOrderForUpdate(ctx, id)
			if err != nil || r.Status != OrderPendingPayment {
				return err
			}
			return closeUnpaidTx(ctx, qt, r, "payment_timeout")
		})
		if err != nil {
			return i, err
		}
	}
	return len(ids), nil
}

func (s *service) BuyerOrders(ctx context.Context, after *httpx.Cursor, limit int) (httpx.Page[Order], error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return httpx.Page[Order]{}, err
	}
	arg := store.ListBuyerOrdersParams{BuyerID: p.UserID, RowLimit: httpx.RowLimit(limit)}
	if after != nil {
		arg.AfterAt, arg.AfterID = &after.At, uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.q.ListBuyerOrders(ctx, arg)
	if err != nil {
		return httpx.Page[Order]{}, err
	}
	return s.orderPage(ctx, rows, limit)
}

func (s *service) orderPage(ctx context.Context, rows []store.ShopOrder, limit int) (httpx.Page[Order], error) {
	items := make([]Order, len(rows))
	for i, r := range rows {
		o, err := s.load(ctx, s.q, r)
		if err != nil {
			return httpx.Page[Order]{}, err
		}
		items[i] = o
	}
	return httpx.BuildPage(items, limit, func(o Order) httpx.Cursor { return httpx.Cursor{At: o.CreatedAt, ID: o.ID} }), nil
}

func (s *service) SellerOrders(ctx context.Context, status string, after *httpx.Cursor, limit int) (httpx.Page[Order], error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return httpx.Page[Order]{}, err
	}
	arg := store.ListSellerOrdersParams{SellerID: p.UserID, RowLimit: httpx.RowLimit(limit)}
	if status != "" {
		arg.Status = &status
	}
	if after != nil {
		arg.AfterAt, arg.AfterID = &after.At, uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.q.ListSellerOrders(ctx, arg)
	if err != nil {
		return httpx.Page[Order]{}, err
	}
	return s.orderPage(ctx, rows, limit)
}

func (s *service) Order(ctx context.Context, id uuid.UUID) (Order, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return Order{}, err
	}
	r, err := s.q.GetOrder(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && r.BuyerID != p.UserID && (r.SellerID != p.UserID || r.Status == OrderPendingPayment)) {
		return Order{}, httpx.NotFound("")
	} else if err != nil {
		return Order{}, err
	}
	return s.load(ctx, s.q, r)
}

type party int

const (
	asBuyer party = iota
	asSeller
)

// act runs f on a locked order the caller is the buyer or seller of.
func (s *service) act(ctx context.Context, id uuid.UUID, who party, f func(q *store.Queries, tx pgx.Tx, r store.ShopOrder) (store.ShopOrder, error)) (Order, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return Order{}, err
	}
	var out Order
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		r, err := q.GetOrderForUpdate(ctx, id)
		owner := r.BuyerID
		if who == asSeller {
			owner = r.SellerID
		}
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && owner != p.UserID) {
			return httpx.NotFound("")
		} else if err != nil {
			return err
		}
		if r, err = f(q, tx, r); err != nil {
			return err
		}
		out, err = s.load(ctx, q, r)
		return err
	})
	return out, err
}

func wrongState(r store.ShopOrder) error {
	return httpx.Conflict("the order is " + strings.ReplaceAll(r.Status, "_", " "))
}

// refundTx pays a paid order's money back to the buyer: the provider
// refunds, then escrow goes back out through provider clearing.
func (s *service) refundTx(ctx context.Context, tx pgx.Tx, r store.ShopOrder, callProvider bool) error {
	if callProvider {
		if s.payments == nil || r.ProviderRef == nil {
			return httpx.Unavailable("payment-provider", "Payment provider unavailable", "refunds need the payment provider")
		}
		if err := s.payments.Refund(ctx, *r.ProviderRef, strings.TrimSpace(r.Currency), r.TotalMinor); err != nil {
			slog.ErrorContext(ctx, "shop: refund failed", "order", r.ID, "err", err)
			return httpx.Unavailable("payment-provider", "Payment provider unavailable", "the refund did not go through; try again")
		}
	}
	return payments.PostTx(ctx, tx, "shop_refund", r.ID, systemActor, strings.TrimSpace(r.Currency),
		payments.Leg{Code: payments.AccountShopEscrow, Owner: r.SellerID, Amount: r.TotalMinor},
		payments.Leg{Code: payments.AccountProviderClearing, Amount: -r.TotalMinor})
}

// systemActor records ledger entries made by webhooks and jobs.
var systemActor = uuid.Nil

func (s *service) CancelOrder(ctx context.Context, id uuid.UUID, reason string) (Order, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return Order{}, err
	}
	reason = strings.TrimSpace(reason)
	if len([]rune(reason)) > 200 {
		return Order{}, httpx.Validation("", httpx.FieldError{Field: "reason", Message: "must be at most 200 characters"})
	}
	r, err := s.q.GetOrder(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, httpx.NotFound("")
	} else if err != nil {
		return Order{}, err
	}
	who := asBuyer
	if r.SellerID == p.UserID {
		who = asSeller
	}
	return s.act(ctx, id, who, func(q *store.Queries, tx pgx.Tx, r store.ShopOrder) (store.ShopOrder, error) {
		why := reason
		if why == "" {
			why = map[party]string{asBuyer: "cancelled_by_buyer", asSeller: "cancelled_by_seller"}[who]
		}
		switch {
		case r.Status == OrderPendingPayment && who == asBuyer:
			if err := closeUnpaidTx(ctx, q, r, why); err != nil {
				return r, err
			}
			return q.GetOrder(ctx, r.ID)
		case r.Status == OrderPaid:
			if err := s.refundTx(ctx, tx, r, true); err != nil {
				return r, err
			}
			if err := restock(ctx, q, r.ID); err != nil {
				return r, err
			}
			return q.UpdateOrderStatus(ctx, store.UpdateOrderStatusParams{ID: r.ID, Status: OrderCancelled, CancelReason: &why})
		}
		return r, wrongState(r)
	})
}

var (
	carrierPattern = func(s string) bool {
		n := len([]rune(s))
		return n >= 2 && n <= 40 && strings.TrimSpace(s) == s
	}
	trackingPattern = func(s string) bool {
		if len(s) < 4 || len(s) > 40 {
			return false
		}
		for _, c := range s {
			if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.') {
				return false
			}
		}
		return true
	}
)

func validShipping(carrier, tracking string) error {
	var fields []httpx.FieldError
	if !carrierPattern(strings.TrimSpace(carrier)) {
		fields = append(fields, httpx.FieldError{Field: "carrier", Message: "must be 2 to 40 characters, without spaces at the ends"})
	}
	if !trackingPattern(tracking) {
		fields = append(fields, httpx.FieldError{Field: "tracking_number", Message: "must be 4 to 40 letters, digits, dots, dashes or underscores"})
	}
	if len(fields) > 0 {
		return httpx.Validation("", fields...)
	}
	return nil
}

func (s *service) ShipOrder(ctx context.Context, id uuid.UUID, carrier, tracking string) (Order, error) {
	if err := validShipping(carrier, tracking); err != nil {
		return Order{}, err
	}
	carrier = strings.TrimSpace(carrier)
	return s.act(ctx, id, asSeller, func(q *store.Queries, _ pgx.Tx, r store.ShopOrder) (store.ShopOrder, error) {
		if r.Status != OrderPaid {
			return r, wrongState(r)
		}
		return q.UpdateOrderStatus(ctx, store.UpdateOrderStatusParams{ID: r.ID, Status: OrderShipped, Carrier: &carrier, TrackingNumber: &tracking})
	})
}

func (s *service) ConfirmDelivery(ctx context.Context, id uuid.UUID) (Order, error) {
	return s.act(ctx, id, asBuyer, func(q *store.Queries, _ pgx.Tx, r store.ShopOrder) (store.ShopOrder, error) {
		if r.Status != OrderShipped {
			return r, wrongState(r)
		}
		return q.UpdateOrderStatus(ctx, store.UpdateOrderStatusParams{ID: r.ID, Status: OrderDelivered})
	})
}

func (s *service) RequestReturn(ctx context.Context, id uuid.UUID, reason, details string) (Order, error) {
	if !slices.Contains(ReturnReasons, reason) {
		return Order{}, httpx.Validation("", httpx.FieldError{Field: "reason", Message: "must be one of " + strings.Join(ReturnReasons, ", ")})
	}
	details = strings.TrimSpace(details)
	if len([]rune(details)) > 1000 {
		return Order{}, httpx.Validation("", httpx.FieldError{Field: "details", Message: "must be at most 1000 characters"})
	}
	return s.act(ctx, id, asBuyer, func(q *store.Queries, _ pgx.Tx, r store.ShopOrder) (store.ShopOrder, error) {
		if r.Status != OrderDelivered {
			return r, wrongState(r)
		}
		if r.DeliveredAt != nil && s.now().Sub(*r.DeliveredAt) > ReturnWindow {
			return r, httpx.Unprocessable("return-window-closed", "Too late to return", "returns are possible for 7 days after delivery")
		}
		if _, err := q.GetReturn(ctx, r.ID); err == nil {
			return r, httpx.Conflict("a return was already requested for this order")
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return r, err
		}
		_, err := q.InsertReturn(ctx, store.InsertReturnParams{OrderID: r.ID, Reason: reason, Details: details})
		return r, err
	})
}

func (s *service) DecideReturn(ctx context.Context, id uuid.UUID, approve bool, note string) (Order, error) {
	note = strings.TrimSpace(note)
	if len([]rune(note)) > 500 {
		return Order{}, httpx.Validation("", httpx.FieldError{Field: "note", Message: "must be at most 500 characters"})
	}
	if !approve && note == "" {
		return Order{}, httpx.Unprocessable("return-note-required", "Say why", "add a note for the buyer when you decline a return")
	}
	return s.act(ctx, id, asSeller, func(q *store.Queries, _ pgx.Tx, r store.ShopOrder) (store.ShopOrder, error) {
		ret, err := q.GetReturn(ctx, r.ID)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && ret.Status != ReturnRequested) {
			return r, httpx.Conflict("there is no return request waiting on this order")
		} else if err != nil {
			return r, err
		}
		status := ReturnDeclined
		if approve {
			status = ReturnApproved
		}
		var n *string
		if note != "" {
			n = &note
		}
		_, err = q.UpdateReturn(ctx, store.UpdateReturnParams{OrderID: r.ID, Status: status, SellerNote: n})
		return r, err
	})
}

func (s *service) ReturnShipped(ctx context.Context, id uuid.UUID, carrier, tracking string) (Order, error) {
	if err := validShipping(carrier, tracking); err != nil {
		return Order{}, err
	}
	carrier = strings.TrimSpace(carrier)
	return s.act(ctx, id, asBuyer, func(q *store.Queries, _ pgx.Tx, r store.ShopOrder) (store.ShopOrder, error) {
		ret, err := q.GetReturn(ctx, r.ID)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && ret.Status != ReturnApproved) {
			return r, httpx.Conflict("the return is not approved")
		} else if err != nil {
			return r, err
		}
		_, err = q.UpdateReturn(ctx, store.UpdateReturnParams{OrderID: r.ID, Status: ReturnShippedBack, Carrier: &carrier, TrackingNumber: &tracking})
		return r, err
	})
}

func (s *service) ReturnReceived(ctx context.Context, id uuid.UUID) (Order, error) {
	return s.act(ctx, id, asSeller, func(q *store.Queries, tx pgx.Tx, r store.ShopOrder) (store.ShopOrder, error) {
		ret, err := q.GetReturn(ctx, r.ID)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && ret.Status != ReturnShippedBack) {
			return r, httpx.Conflict("the return has not been sent back")
		} else if err != nil {
			return r, err
		}
		if r.Status != OrderDelivered {
			return r, wrongState(r)
		}
		if err := s.refundTx(ctx, tx, r, true); err != nil {
			return r, err
		}
		if err := restock(ctx, q, r.ID); err != nil {
			return r, err
		}
		if _, err := q.UpdateReturn(ctx, store.UpdateReturnParams{OrderID: r.ID, Status: ReturnRefunded}); err != nil {
			return r, err
		}
		return q.UpdateOrderStatus(ctx, store.UpdateOrderStatusParams{ID: r.ID, Status: OrderRefunded})
	})
}

func (s *service) HandlePayment(ctx context.Context, provider string, e PaymentEvent) error {
	var refund *store.ShopOrder
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		r, err := q.GetOrderByRefForUpdate(ctx, store.GetOrderByRefForUpdateParams{Provider: provider, ProviderRef: &e.Ref})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrUnknownCheckout
		} else if err != nil {
			return err
		}
		if n, err := q.InsertPaymentEvent(ctx, store.InsertPaymentEventParams{Provider: provider, EventID: e.ID}); err != nil || n == 0 {
			return err // n == 0: a replay
		}
		cur := strings.TrimSpace(r.Currency)
		switch e.Type {
		case PaymentFailed:
			if r.Status == OrderPendingPayment {
				return closeUnpaidTx(ctx, q, r, "payment_failed")
			}
		case PaymentCompleted:
			if e.Currency != cur || e.AmountMinor != r.TotalMinor {
				slog.ErrorContext(ctx, "shop: paid amount does not match the order", "order", r.ID, "currency", e.Currency, "minor", e.AmountMinor)
				if r.Status == OrderPendingPayment {
					return closeUnpaidTx(ctx, q, r, "amount_mismatch")
				}
				return nil
			}
			if r.Status != OrderPendingPayment {
				if r.PaidAt != nil {
					return nil // already paid: the provider resent the result
				}
				// Paid after the order expired or was cancelled: give it back.
				slog.WarnContext(ctx, "shop: payment for a closed order; refunding", "order", r.ID, "status", r.Status)
				refund = &r
				return nil
			}
			if err := payments.PostTx(ctx, tx, "shop_order_paid", r.ID, systemActor, cur,
				payments.Leg{Code: payments.AccountProviderClearing, Amount: r.TotalMinor},
				payments.Leg{Code: payments.AccountShopEscrow, Owner: r.SellerID, Amount: -r.TotalMinor}); err != nil {
				return err
			}
			items, err := q.ListOrderItems(ctx, r.ID)
			if err != nil {
				return err
			}
			for _, it := range items {
				if err := q.AddSold(ctx, store.AddSoldParams{ID: it.ProductID, Quantity: int64(it.Quantity)}); err != nil {
					return err
				}
			}
			if err := q.ClearCartForOrder(ctx, store.ClearCartForOrderParams{OrderID: r.ID, UserID: r.BuyerID}); err != nil {
				return err
			}
			_, err = q.UpdateOrderStatus(ctx, store.UpdateOrderStatusParams{ID: r.ID, Status: OrderPaid})
			return err
		case PaymentRefunded, PaymentDisputed:
			switch r.Status {
			case OrderPaid, OrderShipped, OrderDelivered:
				if err := s.refundTx(ctx, tx, r, false); err != nil {
					return err
				}
				reason := "refunded_by_provider"
				if e.Type == PaymentDisputed {
					reason = "charged_back"
				}
				_, err := q.UpdateOrderStatus(ctx, store.UpdateOrderStatusParams{ID: r.ID, Status: OrderRefunded, CancelReason: &reason})
				return err
			case OrderCompleted:
				// The seller was already paid: finance recovers it by hand.
				slog.ErrorContext(ctx, "shop: refund or chargeback after the seller was paid", "order", r.ID, "type", e.Type)
			}
		}
		return nil
	})
	if err == nil && refund != nil && s.payments != nil && refund.ProviderRef != nil {
		if rerr := s.payments.Refund(ctx, *refund.ProviderRef, strings.TrimSpace(refund.Currency), e.AmountMinor); rerr != nil {
			slog.ErrorContext(ctx, "shop: refund of a late payment failed", "order", refund.ID, "err", rerr)
		}
	}
	return err
}

// AutoDeliver marks shipped orders delivered once the buyer had
// AutoDeliverAfter to confirm. core-api runs it every hour.
func AutoDeliver(ctx context.Context, pool *pgxpool.Pool, now time.Time) (int, error) {
	q := store.New(pool)
	ids, err := q.ShippedOrdersBefore(ctx, new(now.Add(-AutoDeliverAfter)))
	if err != nil {
		return 0, err
	}
	for i, id := range ids {
		err := db.InTx(ctx, pool, func(tx pgx.Tx) error {
			qt := q.WithTx(tx)
			r, err := qt.GetOrderForUpdate(ctx, id)
			if err != nil || r.Status != OrderShipped {
				return err
			}
			_, err = qt.UpdateOrderStatus(ctx, store.UpdateOrderStatusParams{ID: r.ID, Status: OrderDelivered})
			return err
		})
		if err != nil {
			return i, err
		}
	}
	return len(ids), nil
}

// Commission is Loop's share of an order total, rounded to the nearest
// minor unit.
func Commission(totalMinor int64) int64 {
	return (totalMinor*CommissionPercent + 50) / 100
}

// Settle pays sellers for delivered orders once the return window closed
// with no open return: escrow moves to the seller's payee liability, less
// Loop's commission, and the order is completed. core-api runs it every
// hour.
func Settle(ctx context.Context, pool *pgxpool.Pool, now time.Time) (int, error) {
	q := store.New(pool)
	ids, err := q.SettleDueOrders(ctx, new(now.Add(-ReturnWindow)))
	if err != nil {
		return 0, err
	}
	for i, id := range ids {
		err := db.InTx(ctx, pool, func(tx pgx.Tx) error {
			qt := q.WithTx(tx)
			r, err := qt.GetOrderForUpdate(ctx, id)
			if err != nil || r.Status != OrderDelivered {
				return err
			}
			if ret, err := qt.GetReturn(ctx, r.ID); err == nil && ret.Status != ReturnDeclined {
				return nil // a return opened since the list was read
			} else if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			fee := Commission(r.TotalMinor)
			payout := r.TotalMinor - fee
			if err := payments.PostTx(ctx, tx, "shop_order_settled", r.ID, systemActor, strings.TrimSpace(r.Currency),
				payments.Leg{Code: payments.AccountShopEscrow, Owner: r.SellerID, Amount: r.TotalMinor},
				payments.Leg{Code: payments.AccountPayeeLiability, Owner: r.SellerID, Amount: -payout},
				payments.Leg{Code: payments.AccountShopCommission, Amount: -fee}); err != nil {
				return err
			}
			_, err = qt.CompleteOrder(ctx, store.CompleteOrderParams{ID: r.ID, CommissionMinor: pgtype.Int8{Int64: fee, Valid: true}, PayoutMinor: pgtype.Int8{Int64: payout, Valid: true}})
			return err
		})
		if err != nil {
			return i, err
		}
	}
	return len(ids), nil
}
