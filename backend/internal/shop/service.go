// Package shop owns the Shop (ADR 0037): seller accounts, their product
// catalogue, and product review by moderators. Orders, returns and seller
// settlement build on it in later sprints. Authorization is checked here.
package shop

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/audit"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/db"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/images"
	"github.com/benjipro-bayou/loop-media/backend/internal/shop/store"
)

// MinSellerAge is the youngest age that may sell (ADR 0037).
const MinSellerAge = 18

// MaxImages is the most photos a product can have.
const MaxImages = 8

// Seller statuses.
const (
	SellerPending   = "pending"
	SellerApproved  = "approved"
	SellerRejected  = "rejected"
	SellerSuspended = "suspended"
)

// Product statuses.
const (
	ProductDraft    = "draft"
	ProductInReview = "in_review"
	ProductLive     = "live"
	ProductRejected = "rejected"
	ProductRemoved  = "removed"
	ProductArchived = "archived"
)

// Categories a product can be listed under.
var Categories = []string{"fashion", "beauty", "home", "kitchen", "electronics", "sports", "toys", "books", "crafts", "other"}

// Currencies a seller can price in.
var Currencies = []string{"USD", "ETB"}

// Seller is a user who sells in the Shop.
type Seller struct {
	UserID    uuid.UUID
	Name      string
	Country   string
	Currency  string
	Status    string
	Note      string
	CreatedAt time.Time
	DecidedAt *time.Time
}

// Product is one catalogue entry.
type Product struct {
	ID           uuid.UUID
	SellerID     uuid.UUID
	SellerName   string
	Title        string
	Description  string
	Category     string
	SKU          string
	Currency     string
	PriceMinor   int64
	Stock        int
	Images       []uuid.UUID
	Status       string
	RejectReason string
	Sold         int64
	CreatedAt    time.Time
	UpdatedAt    time.Time
	PublishedAt  *time.Time
}

// ProductInput is what a seller sets on a product. On an update, nil
// fields stay as they are.
type ProductInput struct {
	Title       *string
	Description *string
	Category    *string
	SKU         *string
	PriceMinor  *int64
	// Currency must be the seller's currency when given.
	Currency *string
	Stock    *int
	// Images reorders or removes photos (a subset of the current ones).
	Images *[]uuid.UUID
}

// Counts is a seller's products by state (Seller Center overview).
type Counts struct {
	Live, Drafts, InReview, NeedsAttention int64
}

// Filter narrows the public catalogue.
type Filter struct {
	Category string
	SellerID uuid.UUID
	Query    string
}

// ImageStore keeps product photos where the media gateway serves them.
type ImageStore interface {
	Put(ctx context.Context, key string, data []byte, contentType string) error
	Remove(ctx context.Context, key string) error
}

// ImageKey is where a product photo is stored, under the media bucket.
func ImageKey(product, image uuid.UUID) string {
	return "products/" + product.String() + "/" + image.String() + ".jpg"
}

// Service is the shop's API.
type Service interface {
	Orders
	Pins

	// Seller is the caller's seller account (404 if they never applied).
	Seller(ctx context.Context) (Seller, error)
	// Apply creates or changes the caller's seller application (18+).
	// An approved seller can only change the shop name.
	Apply(ctx context.Context, name, country, currency string) (Seller, error)
	// SellerProducts lists the caller's products, newest first.
	SellerProducts(ctx context.Context, status string, after *httpx.Cursor, limit int) (httpx.Page[Product], error)
	// SellerCounts is the caller's products by state.
	SellerCounts(ctx context.Context) (Counts, error)
	// CreateProduct adds a draft (approved sellers only).
	CreateProduct(ctx context.Context, in ProductInput) (Product, error)
	// UpdateProduct changes the caller's product. Changing what buyers
	// read or see on a live product sends it back to review.
	UpdateProduct(ctx context.Context, id uuid.UUID, in ProductInput) (Product, error)
	// AddImage stores a photo (JPEG or PNG, re-encoded) on the product.
	AddImage(ctx context.Context, id uuid.UUID, data []byte) (Product, error)
	// Submit sends a product to review.
	Submit(ctx context.Context, id uuid.UUID) (Product, error)
	// Archive takes a product off sale.
	Archive(ctx context.Context, id uuid.UUID) (Product, error)

	// Products is the public catalogue: live products of approved sellers.
	Products(ctx context.Context, f Filter, after *httpx.Cursor, limit int) (httpx.Page[Product], error)
	// Product is a live product, or one of the caller's own in any state.
	Product(ctx context.Context, id uuid.UUID) (Product, error)

	// Sellers lists seller applications by status (moderators, step-up).
	Sellers(ctx context.Context, status string, after *httpx.Cursor, limit int) (httpx.Page[Seller], error)
	// DecideSeller approves, rejects or suspends a seller (audited).
	DecideSeller(ctx context.Context, user uuid.UUID, decision, note string) (Seller, error)
	// ReviewQueue lists products waiting for review, oldest first.
	ReviewQueue(ctx context.Context, after *httpx.Cursor, limit int) (httpx.Page[Product], error)
	// DecideProduct approves or rejects a product in review, or removes a
	// live one (audited).
	DecideProduct(ctx context.Context, id uuid.UUID, decision, reason string) (Product, error)
}

type service struct {
	pool     *pgxpool.Pool
	q        *store.Queries
	stepUp   authz.StepUpPolicy
	images   ImageStore
	payments Payments
	pins     PinTargets
	now      func() time.Time
}

// New returns the shop service. images may be nil (no photo uploads).
func New(pool *pgxpool.Pool, stepUp authz.StepUpPolicy, images ImageStore, opts ...Option) Service {
	s := &service{pool: pool, q: store.New(pool), stepUp: stepUp, images: images, now: time.Now}
	for _, o := range opts {
		o(s)
	}
	return s
}

// Option configures the shop service.
type Option func(*service)

// WithPayments sets the payment provider used for checkout and refunds.
// Without one, checkout answers 422 payments-unavailable.
func WithPayments(p Payments) Option { return func(s *service) { s.payments = p } }

var (
	countryCode = regexp.MustCompile(`^[A-Z]{2}$`)
	skuPattern  = regexp.MustCompile(`^[A-Za-z0-9._-]{1,40}$`)
)

func toSeller(r store.ShopSeller) Seller {
	out := Seller{UserID: r.UserID, Name: r.Name, Country: r.Country, Currency: strings.TrimSpace(r.Currency), Status: r.Status, CreatedAt: r.CreatedAt, DecidedAt: r.DecidedAt}
	if r.Note != nil {
		out.Note = *r.Note
	}
	return out
}

func toProduct(r store.ShopProduct) Product {
	out := Product{ID: r.ID, SellerID: r.SellerID, Title: r.Title, Description: r.Description, Category: r.Category, Currency: strings.TrimSpace(r.Currency),
		PriceMinor: r.PriceMinor, Stock: int(r.Stock), Images: r.Images, Status: r.Status, Sold: r.Sold, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		PublishedAt: r.PublishedAt}
	if out.Images == nil {
		out.Images = []uuid.UUID{}
	}
	if r.Sku != nil {
		out.SKU = *r.Sku
	}
	if r.RejectReason != nil {
		out.RejectReason = *r.RejectReason
	}
	return out
}

// withSellerNames fills SellerName on each product.
func (s *service) withSellerNames(ctx context.Context, ps []Product) error {
	names := map[uuid.UUID]string{}
	for i := range ps {
		n, ok := names[ps[i].SellerID]
		if !ok {
			sl, err := s.q.GetSeller(ctx, ps[i].SellerID)
			if err != nil {
				return err
			}
			n = sl.Name
			names[ps[i].SellerID] = n
		}
		ps[i].SellerName = n
	}
	return nil
}

func (s *service) Seller(ctx context.Context) (Seller, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return Seller{}, err
	}
	r, err := s.q.GetSeller(ctx, p.UserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Seller{}, httpx.NotFound("you have not applied to sell")
	} else if err != nil {
		return Seller{}, err
	}
	return toSeller(r), nil
}

func (s *service) Apply(ctx context.Context, name, country, currency string) (Seller, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return Seller{}, err
	}
	if age, ok := p.Age(s.now()); !ok || age < MinSellerAge {
		return Seller{}, httpx.Unprocessable("seller-age", "Selling is for adults", "you must be 18 or older, with a birth date on your account, to sell")
	}
	name = strings.TrimSpace(name)
	var fields []httpx.FieldError
	if n := len([]rune(name)); n < 2 || n > 60 {
		fields = append(fields, httpx.FieldError{Field: "name", Message: "must be 2 to 60 characters"})
	}
	if !countryCode.MatchString(country) {
		fields = append(fields, httpx.FieldError{Field: "country", Message: "must be an ISO 3166 alpha-2 code"})
	}
	if !slices.Contains(Currencies, currency) {
		fields = append(fields, httpx.FieldError{Field: "currency", Message: "must be USD or ETB"})
	}
	if len(fields) > 0 {
		return Seller{}, httpx.Validation("", fields...)
	}
	var out Seller
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		cur, err := q.GetSeller(ctx, p.UserID)
		switch {
		case errors.Is(err, pgx.ErrNoRows) || (err == nil && (cur.Status == SellerPending || cur.Status == SellerRejected)):
			r, err := q.UpsertSellerApplication(ctx, store.UpsertSellerApplicationParams{UserID: p.UserID, Name: name, Country: country, Currency: currency})
			out = toSeller(r)
			return err
		case err != nil:
			return err
		case cur.Status == SellerSuspended:
			return httpx.Unprocessable("seller-suspended", "Seller account suspended", "contact support about your seller account")
		case cur.Country != country || strings.TrimSpace(cur.Currency) != currency:
			return httpx.Unprocessable("seller-approved", "Seller already approved", "an approved seller can change only the shop name; contact support to change country or currency")
		}
		r, err := q.RenameSeller(ctx, store.RenameSellerParams{UserID: p.UserID, Name: name})
		out = toSeller(r)
		return err
	})
	return out, err
}

// approvedSeller is the caller as an approved seller.
func (s *service) approvedSeller(ctx context.Context, q *store.Queries) (store.ShopSeller, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return store.ShopSeller{}, err
	}
	sl, err := q.GetSeller(ctx, p.UserID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && sl.Status != SellerApproved) {
		return store.ShopSeller{}, httpx.Unprocessable("seller-not-approved", "Not an approved seller", "apply to sell and wait for approval before adding products")
	} else if err != nil {
		return store.ShopSeller{}, err
	}
	return sl, nil
}

func (s *service) SellerProducts(ctx context.Context, status string, after *httpx.Cursor, limit int) (httpx.Page[Product], error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return httpx.Page[Product]{}, err
	}
	arg := store.ListSellerProductsParams{SellerID: p.UserID, RowLimit: httpx.RowLimit(limit)}
	if status != "" {
		arg.Status = &status
	}
	if after != nil {
		arg.AfterAt, arg.AfterID = &after.At, uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.q.ListSellerProducts(ctx, arg)
	if err != nil {
		return httpx.Page[Product]{}, err
	}
	items := make([]Product, len(rows))
	for i, r := range rows {
		items[i] = toProduct(r)
	}
	if err := s.withSellerNames(ctx, items); err != nil {
		return httpx.Page[Product]{}, err
	}
	return httpx.BuildPage(items, limit, func(p Product) httpx.Cursor { return httpx.Cursor{At: p.CreatedAt, ID: p.ID} }), nil
}

func (s *service) SellerCounts(ctx context.Context) (Counts, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return Counts{}, err
	}
	c, err := s.q.SellerProductCounts(ctx, p.UserID)
	if err != nil {
		return Counts{}, err
	}
	return Counts{Live: c.Live, Drafts: c.Drafts, InReview: c.InReview, NeedsAttention: c.NeedsAttention}, nil
}

// apply validates in and applies it to cur. It reports whether anything a
// buyer reads or sees changed.
func apply(cur *store.ShopProduct, in ProductInput) (bool, error) {
	var fields []httpx.FieldError
	content := false
	if in.Title != nil {
		t := strings.TrimSpace(*in.Title)
		if n := len([]rune(t)); n < 3 || n > 120 {
			fields = append(fields, httpx.FieldError{Field: "title", Message: "must be 3 to 120 characters"})
		}
		content = content || t != cur.Title
		cur.Title = t
	}
	if in.Description != nil {
		d := strings.TrimSpace(*in.Description)
		if len([]rune(d)) > 4000 {
			fields = append(fields, httpx.FieldError{Field: "description", Message: "must be at most 4000 characters"})
		}
		content = content || d != cur.Description
		cur.Description = d
	}
	if in.Category != nil {
		if !slices.Contains(Categories, *in.Category) {
			fields = append(fields, httpx.FieldError{Field: "category", Message: "is not a Shop category"})
		}
		content = content || *in.Category != cur.Category
		cur.Category = *in.Category
	}
	if in.SKU != nil {
		if *in.SKU == "" {
			cur.Sku = nil
		} else if !skuPattern.MatchString(*in.SKU) {
			fields = append(fields, httpx.FieldError{Field: "sku", Message: "must be 1 to 40 letters, digits, dots, dashes or underscores"})
		} else {
			cur.Sku = in.SKU
		}
	}
	if in.PriceMinor != nil {
		if *in.PriceMinor < 1 || *in.PriceMinor > 100_000_000 {
			fields = append(fields, httpx.FieldError{Field: "price.minor_units", Message: "must be 1 to 100000000"})
		}
		cur.PriceMinor = *in.PriceMinor
	}
	if in.Currency != nil && *in.Currency != strings.TrimSpace(cur.Currency) {
		fields = append(fields, httpx.FieldError{Field: "price.currency", Message: "must be your shop currency, " + strings.TrimSpace(cur.Currency)})
	}
	if in.Stock != nil {
		if *in.Stock < 0 || *in.Stock > 1_000_000 {
			fields = append(fields, httpx.FieldError{Field: "stock", Message: "must be 0 to 1000000"})
		}
		cur.Stock = int32(min(max(*in.Stock, 0), 1_000_000)) // #nosec G115 -- clamped
	}
	if in.Images != nil {
		imgs := *in.Images
		seen := map[uuid.UUID]bool{}
		for _, id := range imgs {
			if !slices.Contains(cur.Images, id) || seen[id] {
				fields = append(fields, httpx.FieldError{Field: "images", Message: "must list photos already on the product, once each"})
				break
			}
			seen[id] = true
		}
		content = content || !slices.Equal(imgs, cur.Images)
		cur.Images = imgs
	}
	if len(fields) > 0 {
		return false, httpx.Validation("", fields...)
	}
	return content, nil
}

func (s *service) CreateProduct(ctx context.Context, in ProductInput) (Product, error) {
	sl, err := s.approvedSeller(ctx, s.q)
	if err != nil {
		return Product{}, err
	}
	if in.Title == nil || in.Category == nil || in.PriceMinor == nil {
		var fields []httpx.FieldError
		for f, v := range map[string]bool{"title": in.Title == nil, "category": in.Category == nil, "price": in.PriceMinor == nil} {
			if v {
				fields = append(fields, httpx.FieldError{Field: f, Message: "is required"})
			}
		}
		slices.SortFunc(fields, func(a, b httpx.FieldError) int { return strings.Compare(a.Field, b.Field) })
		return Product{}, httpx.Validation("", fields...)
	}
	draft := store.ShopProduct{Currency: sl.Currency}
	if _, err := apply(&draft, in); err != nil {
		return Product{}, err
	}
	r, err := s.q.InsertProduct(ctx, store.InsertProductParams{ID: uuid.New(), SellerID: sl.UserID, Title: draft.Title, Description: draft.Description,
		Category: draft.Category, Sku: draft.Sku, Currency: sl.Currency, PriceMinor: draft.PriceMinor, Stock: draft.Stock})
	if err != nil {
		return Product{}, err
	}
	out := toProduct(r)
	out.SellerName = sl.Name
	return out, nil
}

// ownProduct locks the caller's product for a change.
func ownProduct(ctx context.Context, q *store.Queries, seller uuid.UUID, id uuid.UUID) (store.ShopProduct, error) {
	r, err := q.GetProductForUpdate(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && r.SellerID != seller) {
		return r, httpx.NotFound("")
	}
	if err == nil && r.Status == ProductRemoved {
		return r, httpx.Unprocessable("product-removed", "Product removed", "a moderator removed this product; it can't be changed")
	}
	return r, err
}

func save(ctx context.Context, q *store.Queries, r store.ShopProduct) (store.ShopProduct, error) {
	return q.UpdateProduct(ctx, store.UpdateProductParams{ID: r.ID, Title: r.Title, Description: r.Description, Category: r.Category, Sku: r.Sku,
		PriceMinor: r.PriceMinor, Stock: r.Stock, Images: r.Images, Status: r.Status, RejectReason: r.RejectReason})
}

// change runs f on the caller's locked product and saves it.
func (s *service) change(ctx context.Context, id uuid.UUID, f func(r *store.ShopProduct) error) (Product, error) {
	var out Product
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		sl, err := s.approvedSeller(ctx, q)
		if err != nil {
			return err
		}
		r, err := ownProduct(ctx, q, sl.UserID, id)
		if err != nil {
			return err
		}
		if err := f(&r); err != nil {
			return err
		}
		r, err = save(ctx, q, r)
		out = toProduct(r)
		out.SellerName = sl.Name
		return err
	})
	return out, err
}

func (s *service) UpdateProduct(ctx context.Context, id uuid.UUID, in ProductInput) (Product, error) {
	return s.change(ctx, id, func(r *store.ShopProduct) error {
		content, err := apply(r, in)
		if err != nil {
			return err
		}
		if content && r.Status == ProductLive {
			r.Status = ProductInReview
		}
		if r.Status == ProductInReview && len(r.Images) == 0 {
			return httpx.Unprocessable("product-needs-photo", "Add a photo", "a product needs at least one photo to be reviewed")
		}
		return nil
	})
}

func (s *service) AddImage(ctx context.Context, id uuid.UUID, data []byte) (Product, error) {
	if s.images == nil {
		return Product{}, httpx.Unprocessable("images-unavailable", "Photos unavailable", "this server has no media storage configured")
	}
	jpg, err := images.JPEG(data)
	if errors.Is(err, images.ErrInvalid) {
		return Product{}, httpx.Validation("", httpx.FieldError{Field: "body", Message: images.InvalidMessage})
	}
	if err != nil {
		return Product{}, err
	}
	img := uuid.New()
	var stored bool
	out, err := s.change(ctx, id, func(r *store.ShopProduct) error {
		if len(r.Images) >= MaxImages {
			return httpx.Unprocessable("too-many-photos", "Too many photos", "a product can have at most 8 photos")
		}
		if err := s.images.Put(ctx, ImageKey(r.ID, img), jpg, "image/jpeg"); err != nil {
			return err
		}
		stored = true
		r.Images = append(r.Images, img)
		if r.Status == ProductLive {
			r.Status = ProductInReview
		}
		return nil
	})
	if err != nil && stored {
		_ = s.images.Remove(ctx, ImageKey(id, img))
	}
	return out, err
}

func (s *service) Submit(ctx context.Context, id uuid.UUID) (Product, error) {
	return s.change(ctx, id, func(r *store.ShopProduct) error {
		switch r.Status {
		case ProductInReview, ProductLive:
			return nil
		}
		if len(r.Images) == 0 {
			return httpx.Unprocessable("product-needs-photo", "Add a photo", "a product needs at least one photo to be reviewed")
		}
		r.Status, r.RejectReason = ProductInReview, nil
		return nil
	})
}

func (s *service) Archive(ctx context.Context, id uuid.UUID) (Product, error) {
	return s.change(ctx, id, func(r *store.ShopProduct) error {
		r.Status = ProductArchived
		return nil
	})
}

func (s *service) Products(ctx context.Context, f Filter, after *httpx.Cursor, limit int) (httpx.Page[Product], error) {
	if _, err := authz.FromContext(ctx); err != nil {
		return httpx.Page[Product]{}, err
	}
	arg := store.ListLiveProductsParams{RowLimit: httpx.RowLimit(limit)}
	if f.Category != "" {
		if !slices.Contains(Categories, f.Category) {
			return httpx.Page[Product]{}, httpx.Validation("", httpx.FieldError{Field: "category", Message: "is not a Shop category"})
		}
		arg.Category = &f.Category
	}
	if f.SellerID != uuid.Nil {
		arg.SellerID = uuid.NullUUID{UUID: f.SellerID, Valid: true}
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		if len([]rune(q)) > 100 {
			return httpx.Page[Product]{}, httpx.Validation("", httpx.FieldError{Field: "q", Message: "must be at most 100 characters"})
		}
		q = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q)
		arg.Q = &q
	}
	if after != nil {
		arg.AfterAt, arg.AfterID = &after.At, uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.q.ListLiveProducts(ctx, arg)
	if err != nil {
		return httpx.Page[Product]{}, err
	}
	items := make([]Product, len(rows))
	for i, r := range rows {
		items[i] = toProduct(r)
	}
	if err := s.withSellerNames(ctx, items); err != nil {
		return httpx.Page[Product]{}, err
	}
	return httpx.BuildPage(items, limit, func(p Product) httpx.Cursor {
		at := p.CreatedAt
		if p.PublishedAt != nil {
			at = *p.PublishedAt
		}
		return httpx.Cursor{At: at, ID: p.ID}
	}), nil
}

func (s *service) Product(ctx context.Context, id uuid.UUID) (Product, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return Product{}, err
	}
	r, err := s.q.GetProduct(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Product{}, httpx.NotFound("")
	} else if err != nil {
		return Product{}, err
	}
	sl, err := s.q.GetSeller(ctx, r.SellerID)
	if err != nil {
		return Product{}, err
	}
	visible := r.Status == ProductLive && sl.Status == SellerApproved && !sl.Away
	if !visible && r.SellerID != p.UserID && !p.HasRole(authz.RoleModerator) {
		return Product{}, httpx.NotFound("")
	}
	out := toProduct(r)
	out.SellerName = sl.Name
	return out, nil
}

func (s *service) moderator(ctx context.Context) (authz.Principal, error) {
	p, err := authz.RequireRole(ctx, authz.RoleModerator)
	if err != nil {
		return p, err
	}
	return p, s.stepUp.Check(p)
}

func (s *service) Sellers(ctx context.Context, status string, after *httpx.Cursor, limit int) (httpx.Page[Seller], error) {
	if _, err := s.moderator(ctx); err != nil {
		return httpx.Page[Seller]{}, err
	}
	if status == "" {
		status = SellerPending
	}
	arg := store.ListSellersParams{Status: status, RowLimit: httpx.RowLimit(limit)}
	if after != nil {
		arg.AfterAt, arg.AfterID = &after.At, uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.q.ListSellers(ctx, arg)
	if err != nil {
		return httpx.Page[Seller]{}, err
	}
	items := make([]Seller, len(rows))
	for i, r := range rows {
		items[i] = toSeller(r)
	}
	return httpx.BuildPage(items, limit, func(s Seller) httpx.Cursor { return httpx.Cursor{At: s.CreatedAt, ID: s.UserID} }), nil
}

func (s *service) DecideSeller(ctx context.Context, user uuid.UUID, decision, note string) (Seller, error) {
	p, err := s.moderator(ctx)
	if err != nil {
		return Seller{}, err
	}
	status := map[string]string{"approve": SellerApproved, "reject": SellerRejected, "suspend": SellerSuspended}[decision]
	if status == "" {
		return Seller{}, httpx.Validation("", httpx.FieldError{Field: "decision", Message: "must be approve, reject or suspend"})
	}
	note = strings.TrimSpace(note)
	if status != SellerApproved && note == "" {
		return Seller{}, httpx.Validation("", httpx.FieldError{Field: "note", Message: "is required to reject or suspend"})
	}
	if len([]rune(note)) > 500 {
		return Seller{}, httpx.Validation("", httpx.FieldError{Field: "note", Message: "must be at most 500 characters"})
	}
	var out Seller
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		cur, err := q.GetSeller(ctx, user)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("")
		} else if err != nil {
			return err
		}
		allowed := map[string][]string{
			SellerApproved:  {SellerPending, SellerSuspended},
			SellerRejected:  {SellerPending},
			SellerSuspended: {SellerApproved},
		}[status]
		if !slices.Contains(allowed, cur.Status) {
			return httpx.Conflict("the seller is " + cur.Status)
		}
		var n *string
		if note != "" {
			n = &note
		}
		r, err := q.DecideSeller(ctx, store.DecideSellerParams{UserID: user, Status: status, Note: n, DecidedBy: uuid.NullUUID{UUID: p.UserID, Valid: true}})
		if err != nil {
			return err
		}
		if status == SellerSuspended {
			if err := q.HideSellerProducts(ctx, user); err != nil {
				return err
			}
		}
		out = toSeller(r)
		return audit.Record(ctx, tx, audit.Entry{ActorID: p.UserID, Action: "shop.seller_" + decision, SubjectType: "seller", SubjectID: user,
			Details: map[string]any{"note": note}})
	})
	return out, err
}

func (s *service) ReviewQueue(ctx context.Context, after *httpx.Cursor, limit int) (httpx.Page[Product], error) {
	if _, err := s.moderator(ctx); err != nil {
		return httpx.Page[Product]{}, err
	}
	arg := store.ListReviewProductsParams{RowLimit: httpx.RowLimit(limit)}
	if after != nil {
		arg.AfterAt, arg.AfterID = &after.At, uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.q.ListReviewProducts(ctx, arg)
	if err != nil {
		return httpx.Page[Product]{}, err
	}
	items := make([]Product, len(rows))
	for i, r := range rows {
		items[i] = toProduct(r)
	}
	if err := s.withSellerNames(ctx, items); err != nil {
		return httpx.Page[Product]{}, err
	}
	return httpx.BuildPage(items, limit, func(p Product) httpx.Cursor { return httpx.Cursor{At: p.UpdatedAt, ID: p.ID} }), nil
}

// Reasons a moderator can give for rejecting or removing a product.
var Reasons = []string{"photo", "description", "prohibited_item", "counterfeit", "misleading_price", "other"}

func (s *service) DecideProduct(ctx context.Context, id uuid.UUID, decision, reason string) (Product, error) {
	p, err := s.moderator(ctx)
	if err != nil {
		return Product{}, err
	}
	from, to := map[string]string{"approve": ProductInReview, "reject": ProductInReview, "remove": ProductLive}[decision],
		map[string]string{"approve": ProductLive, "reject": ProductRejected, "remove": ProductRemoved}[decision]
	if to == "" {
		return Product{}, httpx.Validation("", httpx.FieldError{Field: "decision", Message: "must be approve, reject or remove"})
	}
	if to != ProductLive && !slices.Contains(Reasons, reason) {
		return Product{}, httpx.Validation("", httpx.FieldError{Field: "reason", Message: "is required to reject or remove: " + strings.Join(Reasons, ", ")})
	}
	var out Product
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		r, err := q.GetProductForUpdate(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("")
		} else if err != nil {
			return err
		}
		if r.Status != from && !(decision == "remove" && r.Status == ProductInReview) {
			return httpx.Conflict("the product is " + r.Status)
		}
		r.Status, r.RejectReason = to, nil
		if to != ProductLive {
			r.RejectReason = &reason
		}
		if r, err = save(ctx, q, r); err != nil {
			return err
		}
		out = toProduct(r)
		return audit.Record(ctx, tx, audit.Entry{ActorID: p.UserID, Action: "shop.product_" + decision, SubjectType: "product", SubjectID: id,
			Details: map[string]any{"reason": reason, "seller_id": r.SellerID.String()}})
	})
	if err != nil {
		return Product{}, err
	}
	ps := []Product{out}
	err = s.withSellerNames(ctx, ps)
	return ps[0], err
}
