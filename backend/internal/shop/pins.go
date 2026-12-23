package shop

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
	"github.com/benjipro-bayou/loop-media/backend/internal/shop/store"
)

// Pin targets.
const (
	PinVideo  = "video"
	PinStream = "stream"
)

// PinTargets finds who made a video or LIVE stream, as the caller may see
// it (404 when they can't). core-api wires the content and live modules.
type PinTargets struct {
	VideoCreator  func(ctx context.Context, id uuid.UUID) (uuid.UUID, error)
	StreamCreator func(ctx context.Context, id uuid.UUID) (uuid.UUID, error)
}

// WithPinTargets enables pinned products on videos and LIVE streams.
func WithPinTargets(t PinTargets) Option { return func(s *service) { s.pins = t } }

// Pin is a product pinned on a video or LIVE stream.
type Pin struct {
	TargetType string
	TargetID   uuid.UUID
	Product    Product
	PinnedAt   time.Time
}

// Pins is the pinned-product API (ADR 0038, "Pinned products").
type Pins interface {
	// Pinned is the product pinned on a video or stream (404 if none, or
	// if the product is no longer on sale).
	Pinned(ctx context.Context, target string, id uuid.UUID) (Pin, error)
	// SetPin pins one of the caller's live products on their own video or
	// stream, replacing any earlier pin.
	SetPin(ctx context.Context, target string, id, product uuid.UUID) (Pin, error)
	// Unpin removes the pin from the caller's video or stream.
	Unpin(ctx context.Context, target string, id uuid.UUID) error
}

func (s *service) creator(ctx context.Context, target string, id uuid.UUID) (uuid.UUID, error) {
	f := s.pins.VideoCreator
	if target == PinStream {
		f = s.pins.StreamCreator
	}
	if f == nil {
		return uuid.Nil, httpx.NotFound("")
	}
	return f(ctx, id)
}

func (s *service) Pinned(ctx context.Context, target string, id uuid.UUID) (Pin, error) {
	if _, err := s.creator(ctx, target, id); err != nil {
		return Pin{}, err
	}
	r, err := s.q.GetPin(ctx, store.GetPinParams{TargetType: target, TargetID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return Pin{}, httpx.NotFound("nothing is pinned here")
	} else if err != nil {
		return Pin{}, err
	}
	return s.pinOut(ctx, r)
}

// pinOut loads the pinned product; a product no longer on sale reads as
// no pin for everyone.
func (s *service) pinOut(ctx context.Context, r store.ShopPin) (Pin, error) {
	pr, err := s.q.GetProduct(ctx, r.ProductID)
	if err != nil {
		return Pin{}, err
	}
	sl, err := s.q.GetSeller(ctx, pr.SellerID)
	if err != nil {
		return Pin{}, err
	}
	if pr.Status != ProductLive || sl.Status != SellerApproved || sl.Away {
		return Pin{}, httpx.NotFound("nothing is pinned here")
	}
	out := toProduct(pr)
	out.SellerName = sl.Name
	return Pin{TargetType: r.TargetType, TargetID: r.TargetID, Product: out, PinnedAt: r.CreatedAt}, nil
}

func (s *service) SetPin(ctx context.Context, target string, id, product uuid.UUID) (Pin, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return Pin{}, err
	}
	owner, err := s.creator(ctx, target, id)
	if err != nil {
		return Pin{}, err
	}
	if owner != p.UserID {
		return Pin{}, httpx.Forbidden("only the creator can pin a product here")
	}
	pr, err := s.q.GetProduct(ctx, product)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && pr.SellerID != p.UserID) {
		return Pin{}, httpx.Unprocessable("pin-not-your-product", "Not your product", "you can pin only products from your own shop")
	} else if err != nil {
		return Pin{}, err
	}
	if pr.Status != ProductLive {
		return Pin{}, httpx.Unprocessable("product-unavailable", "Not on sale", "only products on sale can be pinned")
	}
	r, err := s.q.SetPin(ctx, store.SetPinParams{TargetType: target, TargetID: id, ProductID: product, SellerID: p.UserID})
	if err != nil {
		return Pin{}, err
	}
	return s.pinOut(ctx, r)
}

func (s *service) Unpin(ctx context.Context, target string, id uuid.UUID) error {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return err
	}
	owner, err := s.creator(ctx, target, id)
	if err != nil {
		return err
	}
	if owner != p.UserID {
		return httpx.Forbidden("only the creator can unpin")
	}
	_, err = s.q.DeletePin(ctx, store.DeletePinParams{TargetType: target, TargetID: id})
	return err
}
