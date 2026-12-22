package api

import (
	"context"
	"io"

	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/images"
	"github.com/benjipro-bayou/loop-media/backend/internal/shop"
)

func sellerOut(s shop.Seller) Seller {
	out := Seller{UserId: s.UserID, Name: s.Name, Country: s.Country, Currency: s.Currency, Status: SellerStatus(s.Status), CreatedAt: s.CreatedAt, DecidedAt: s.DecidedAt}
	if s.Note != "" {
		out.Note = &s.Note
	}
	return out
}

func (h *Handlers) productOut(p shop.Product) Product {
	out := Product{Id: p.ID, SellerId: p.SellerID, SellerName: p.SellerName, Title: p.Title, Description: p.Description, Category: ProductCategory(p.Category),
		Price: Money{Currency: p.Currency, MinorUnits: p.PriceMinor}, Stock: p.Stock, Images: make([]ProductImage, len(p.Images)), Status: ProductStatus(p.Status),
		Sold: p.Sold, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt, PublishedAt: p.PublishedAt}
	for i, img := range p.Images {
		out.Images[i] = ProductImage{Id: img, Url: h.MediaBaseURL + "/" + shop.ImageKey(p.ID, img)}
	}
	if p.SKU != "" {
		out.Sku = &p.SKU
	}
	if p.RejectReason != "" {
		out.RejectReason = &p.RejectReason
	}
	return out
}

func (h *Handlers) productPage(page httpx.Page[shop.Product]) ProductPage {
	items := make([]Product, len(page.Items))
	for i, p := range page.Items {
		items[i] = h.productOut(p)
	}
	return ProductPage{Items: items, NextCursor: page.NextCursor}
}

func (h *Handlers) GetMySeller(ctx context.Context, _ GetMySellerRequestObject) (GetMySellerResponseObject, error) {
	s, err := h.S.Shop.Seller(ctx)
	if err != nil {
		return nil, err
	}
	return GetMySeller200JSONResponse(sellerOut(s)), nil
}

func (h *Handlers) ApplySeller(ctx context.Context, req ApplySellerRequestObject) (ApplySellerResponseObject, error) {
	s, err := h.S.Shop.Apply(ctx, req.Body.Name, req.Body.Country, string(req.Body.Currency))
	if err != nil {
		return nil, err
	}
	return ApplySeller200JSONResponse(sellerOut(s)), nil
}

func (h *Handlers) GetSellerSummary(ctx context.Context, _ GetSellerSummaryRequestObject) (GetSellerSummaryResponseObject, error) {
	c, err := h.S.Shop.SellerCounts(ctx)
	if err != nil {
		return nil, err
	}
	return GetSellerSummary200JSONResponse{Live: c.Live, Drafts: c.Drafts, InReview: c.InReview, NeedsAttention: c.NeedsAttention}, nil
}

func (h *Handlers) ListMyProducts(ctx context.Context, req ListMyProductsRequestObject) (ListMyProductsResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	var status string
	if req.Params.Status != nil {
		status = string(*req.Params.Status)
	}
	page, err := h.S.Shop.SellerProducts(ctx, status, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	return ListMyProducts200JSONResponse(h.productPage(page)), nil
}

func (h *Handlers) CreateProduct(ctx context.Context, req CreateProductRequestObject) (CreateProductResponseObject, error) {
	b := req.Body
	cat := string(b.Category)
	in := shop.ProductInput{Title: &b.Title, Description: b.Description, Category: &cat, SKU: b.Sku, PriceMinor: &b.Price.MinorUnits, Currency: &b.Price.Currency, Stock: b.Stock}
	p, err := h.S.Shop.CreateProduct(ctx, in)
	if err != nil {
		return nil, err
	}
	return CreateProduct201JSONResponse(h.productOut(p)), nil
}

func (h *Handlers) UpdateProduct(ctx context.Context, req UpdateProductRequestObject) (UpdateProductResponseObject, error) {
	b := req.Body
	in := shop.ProductInput{Title: b.Title, Description: b.Description, SKU: b.Sku, Stock: b.Stock, Images: b.Images}
	if b.Category != nil {
		cat := string(*b.Category)
		in.Category = &cat
	}
	if b.Price != nil {
		in.PriceMinor, in.Currency = &b.Price.MinorUnits, &b.Price.Currency
	}
	p, err := h.S.Shop.UpdateProduct(ctx, req.ProductId, in)
	if err != nil {
		return nil, err
	}
	return UpdateProduct200JSONResponse(h.productOut(p)), nil
}

func (h *Handlers) AddProductImage(ctx context.Context, req AddProductImageRequestObject) (AddProductImageResponseObject, error) {
	data, err := io.ReadAll(io.LimitReader(req.Body, images.MaxBytes+1))
	if err != nil {
		return nil, err
	}
	p, err := h.S.Shop.AddImage(ctx, req.ProductId, data)
	if err != nil {
		return nil, err
	}
	return AddProductImage201JSONResponse(h.productOut(p)), nil
}

func (h *Handlers) SubmitProduct(ctx context.Context, req SubmitProductRequestObject) (SubmitProductResponseObject, error) {
	p, err := h.S.Shop.Submit(ctx, req.ProductId)
	if err != nil {
		return nil, err
	}
	return SubmitProduct200JSONResponse(h.productOut(p)), nil
}

func (h *Handlers) ArchiveProduct(ctx context.Context, req ArchiveProductRequestObject) (ArchiveProductResponseObject, error) {
	p, err := h.S.Shop.Archive(ctx, req.ProductId)
	if err != nil {
		return nil, err
	}
	return ArchiveProduct200JSONResponse(h.productOut(p)), nil
}

func (h *Handlers) ListProducts(ctx context.Context, req ListProductsRequestObject) (ListProductsResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	var f shop.Filter
	if req.Params.Q != nil {
		f.Query = *req.Params.Q
	}
	if req.Params.Category != nil {
		f.Category = string(*req.Params.Category)
	}
	if req.Params.SellerId != nil {
		f.SellerID = *req.Params.SellerId
	}
	page, err := h.S.Shop.Products(ctx, f, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	return ListProducts200JSONResponse(h.productPage(page)), nil
}

func (h *Handlers) GetProduct(ctx context.Context, req GetProductRequestObject) (GetProductResponseObject, error) {
	p, err := h.S.Shop.Product(ctx, req.ProductId)
	if err != nil {
		return nil, err
	}
	return GetProduct200JSONResponse(h.productOut(p)), nil
}

func (h *Handlers) ListSellerApplications(ctx context.Context, req ListSellerApplicationsRequestObject) (ListSellerApplicationsResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	var status string
	if req.Params.Status != nil {
		status = string(*req.Params.Status)
	}
	page, err := h.S.Shop.Sellers(ctx, status, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	items := make([]Seller, len(page.Items))
	for i, s := range page.Items {
		items[i] = sellerOut(s)
	}
	return ListSellerApplications200JSONResponse{Items: items, NextCursor: page.NextCursor}, nil
}

func (h *Handlers) DecideSeller(ctx context.Context, req DecideSellerRequestObject) (DecideSellerResponseObject, error) {
	var note string
	if req.Body.Note != nil {
		note = *req.Body.Note
	}
	s, err := h.S.Shop.DecideSeller(ctx, req.UserId, string(req.Body.Decision), note)
	if err != nil {
		return nil, err
	}
	return DecideSeller200JSONResponse(sellerOut(s)), nil
}

func (h *Handlers) ListProductReviews(ctx context.Context, req ListProductReviewsRequestObject) (ListProductReviewsResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	page, err := h.S.Shop.ReviewQueue(ctx, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	return ListProductReviews200JSONResponse(h.productPage(page)), nil
}

func (h *Handlers) DecideProduct(ctx context.Context, req DecideProductRequestObject) (DecideProductResponseObject, error) {
	var reason string
	if req.Body.Reason != nil {
		reason = string(*req.Body.Reason)
	}
	p, err := h.S.Shop.DecideProduct(ctx, req.ProductId, string(req.Body.Decision), reason)
	if err != nil {
		return nil, err
	}
	return DecideProduct200JSONResponse(h.productOut(p)), nil
}
