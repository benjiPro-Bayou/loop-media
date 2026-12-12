package api

import (
	"context"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
	"github.com/benjipro-bayou/loop-media/backend/internal/shop"
)

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func (h *Handlers) cartOut(lines []shop.CartLine) Cart {
	out := Cart{Items: make([]CartLine, len(lines))}
	for i, l := range lines {
		out.Items[i] = CartLine{Product: h.productOut(l.Product), Quantity: l.Quantity}
	}
	return out
}

func (h *Handlers) orderOut(o shop.Order) Order {
	a := o.Address
	out := Order{Id: o.ID, BuyerId: o.BuyerID, SellerId: o.SellerID, SellerName: o.SellerName, Status: OrderStatus(o.Status),
		Total: Money{Currency: o.Currency, MinorUnits: o.TotalMinor},
		Address: ShippingAddress{Name: a.Name, Phone: a.Phone, Line1: a.Line1, Line2: optional(a.Line2), City: a.City, Region: optional(a.Region),
			PostalCode: optional(a.PostalCode), Country: a.Country},
		CheckoutUrl: optional(o.CheckoutURL), Carrier: optional(o.Carrier), TrackingNumber: optional(o.TrackingNumber), CancelReason: optional(o.CancelReason),
		Items: make([]OrderItem, len(o.Items)), CreatedAt: o.CreatedAt, PaidAt: o.PaidAt, ShippedAt: o.ShippedAt, DeliveredAt: o.DeliveredAt, ClosedAt: o.ClosedAt}
	for i, it := range o.Items {
		item := OrderItem{ProductId: it.ProductID, Title: it.Title, Price: Money{Currency: o.Currency, MinorUnits: it.PriceMinor}, Quantity: it.Quantity}
		if it.Image != uuid.Nil {
			item.ImageUrl = new(h.MediaBaseURL + "/" + shop.ImageKey(it.ProductID, it.Image))
		}
		out.Items[i] = item
	}
	if o.CommissionMinor != nil && o.PayoutMinor != nil {
		out.Commission = &Money{Currency: o.Currency, MinorUnits: *o.CommissionMinor}
		out.Payout = &Money{Currency: o.Currency, MinorUnits: *o.PayoutMinor}
	}
	if r := o.Return; r != nil {
		out.Return = &OrderReturn{Status: OrderReturnStatus(r.Status), Reason: ReturnReason(r.Reason), Details: r.Details, SellerNote: optional(r.SellerNote),
			Carrier: optional(r.Carrier), TrackingNumber: optional(r.TrackingNumber), CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
	}
	return out
}

func (h *Handlers) orderPage(page httpx.Page[shop.Order]) OrderPage {
	items := make([]Order, len(page.Items))
	for i, o := range page.Items {
		items[i] = h.orderOut(o)
	}
	return OrderPage{Items: items, NextCursor: page.NextCursor}
}

func (h *Handlers) GetCart(ctx context.Context, _ GetCartRequestObject) (GetCartResponseObject, error) {
	lines, err := h.S.Shop.Cart(ctx)
	if err != nil {
		return nil, err
	}
	return GetCart200JSONResponse(h.cartOut(lines)), nil
}

func (h *Handlers) SetCartItem(ctx context.Context, req SetCartItemRequestObject) (SetCartItemResponseObject, error) {
	lines, err := h.S.Shop.SetCartItem(ctx, req.ProductId, req.Body.Quantity)
	if err != nil {
		return nil, err
	}
	return SetCartItem200JSONResponse(h.cartOut(lines)), nil
}

func (h *Handlers) ListMyOrders(ctx context.Context, req ListMyOrdersRequestObject) (ListMyOrdersResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	page, err := h.S.Shop.BuyerOrders(ctx, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	return ListMyOrders200JSONResponse(h.orderPage(page)), nil
}

func (h *Handlers) Checkout(ctx context.Context, req CheckoutRequestObject) (CheckoutResponseObject, error) {
	a := req.Body.Address
	o, err := h.S.Shop.Checkout(ctx, req.Body.SellerId, shop.Address{Name: a.Name, Phone: a.Phone, Line1: a.Line1, Line2: deref(a.Line2), City: a.City,
		Region: deref(a.Region), PostalCode: deref(a.PostalCode), Country: a.Country})
	if err != nil {
		return nil, err
	}
	return Checkout201JSONResponse(h.orderOut(o)), nil
}

func (h *Handlers) GetOrder(ctx context.Context, req GetOrderRequestObject) (GetOrderResponseObject, error) {
	o, err := h.S.Shop.Order(ctx, req.OrderId)
	if err != nil {
		return nil, err
	}
	return GetOrder200JSONResponse(h.orderOut(o)), nil
}

func (h *Handlers) CancelOrder(ctx context.Context, req CancelOrderRequestObject) (CancelOrderResponseObject, error) {
	o, err := h.S.Shop.CancelOrder(ctx, req.OrderId, deref(req.Body.Reason))
	if err != nil {
		return nil, err
	}
	return CancelOrder200JSONResponse(h.orderOut(o)), nil
}

func (h *Handlers) ConfirmDelivery(ctx context.Context, req ConfirmDeliveryRequestObject) (ConfirmDeliveryResponseObject, error) {
	o, err := h.S.Shop.ConfirmDelivery(ctx, req.OrderId)
	if err != nil {
		return nil, err
	}
	return ConfirmDelivery200JSONResponse(h.orderOut(o)), nil
}

func (h *Handlers) ShipOrder(ctx context.Context, req ShipOrderRequestObject) (ShipOrderResponseObject, error) {
	o, err := h.S.Shop.ShipOrder(ctx, req.OrderId, req.Body.Carrier, req.Body.TrackingNumber)
	if err != nil {
		return nil, err
	}
	return ShipOrder200JSONResponse(h.orderOut(o)), nil
}

func (h *Handlers) RequestReturn(ctx context.Context, req RequestReturnRequestObject) (RequestReturnResponseObject, error) {
	o, err := h.S.Shop.RequestReturn(ctx, req.OrderId, string(req.Body.Reason), deref(req.Body.Details))
	if err != nil {
		return nil, err
	}
	return RequestReturn200JSONResponse(h.orderOut(o)), nil
}

func (h *Handlers) DecideReturn(ctx context.Context, req DecideReturnRequestObject) (DecideReturnResponseObject, error) {
	o, err := h.S.Shop.DecideReturn(ctx, req.OrderId, req.Body.Decision == ReturnDecisionApprove, deref(req.Body.Note))
	if err != nil {
		return nil, err
	}
	return DecideReturn200JSONResponse(h.orderOut(o)), nil
}

func (h *Handlers) ShipReturn(ctx context.Context, req ShipReturnRequestObject) (ShipReturnResponseObject, error) {
	o, err := h.S.Shop.ReturnShipped(ctx, req.OrderId, req.Body.Carrier, req.Body.TrackingNumber)
	if err != nil {
		return nil, err
	}
	return ShipReturn200JSONResponse(h.orderOut(o)), nil
}

func (h *Handlers) ReceiveReturn(ctx context.Context, req ReceiveReturnRequestObject) (ReceiveReturnResponseObject, error) {
	o, err := h.S.Shop.ReturnReceived(ctx, req.OrderId)
	if err != nil {
		return nil, err
	}
	return ReceiveReturn200JSONResponse(h.orderOut(o)), nil
}

func (h *Handlers) ListSellerOrders(ctx context.Context, req ListSellerOrdersRequestObject) (ListSellerOrdersResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	var status string
	if req.Params.Status != nil {
		status = string(*req.Params.Status)
	}
	page, err := h.S.Shop.SellerOrders(ctx, status, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	return ListSellerOrders200JSONResponse(h.orderPage(page)), nil
}

func pinTarget(t PinTarget) string {
	if t == PinTargetStreams {
		return shop.PinStream
	}
	return shop.PinVideo
}

func (h *Handlers) pinOut(p shop.Pin) ProductPin {
	t := PinTargetVideos
	if p.TargetType == shop.PinStream {
		t = PinTargetStreams
	}
	return ProductPin{TargetType: t, TargetId: p.TargetID, Product: h.productOut(p.Product), PinnedAt: p.PinnedAt}
}

func (h *Handlers) GetPinnedProduct(ctx context.Context, req GetPinnedProductRequestObject) (GetPinnedProductResponseObject, error) {
	p, err := h.S.Shop.Pinned(ctx, pinTarget(req.TargetType), req.TargetId)
	if err != nil {
		return nil, err
	}
	return GetPinnedProduct200JSONResponse(h.pinOut(p)), nil
}

func (h *Handlers) PinProduct(ctx context.Context, req PinProductRequestObject) (PinProductResponseObject, error) {
	p, err := h.S.Shop.SetPin(ctx, pinTarget(req.TargetType), req.TargetId, req.Body.ProductId)
	if err != nil {
		return nil, err
	}
	return PinProduct200JSONResponse(h.pinOut(p)), nil
}

func (h *Handlers) UnpinProduct(ctx context.Context, req UnpinProductRequestObject) (UnpinProductResponseObject, error) {
	if err := h.S.Shop.Unpin(ctx, pinTarget(req.TargetType), req.TargetId); err != nil {
		return nil, err
	}
	return UnpinProduct204Response{}, nil
}
