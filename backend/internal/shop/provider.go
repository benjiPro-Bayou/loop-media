package shop

import (
	"context"
	"errors"
	"log/slog"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/internal/coins"
)

// CoinsProvider adapts the coins payment provider for orders: coin packs
// and Shop orders share one provider account (ADR 0038).
type CoinsProvider struct{ P coins.Provider }

// Name implements Payments.
func (c CoinsProvider) Name() string { return c.P.Name() }

// Checkout implements Payments.
func (c CoinsProvider) Checkout(ctx context.Context, order, buyer uuid.UUID, currency string, amountMinor int64) (string, string, error) {
	s, err := c.P.CreateCheckout(ctx, coins.Checkout{PurchaseID: order, UserID: buyer, Currency: currency, AmountMinor: amountMinor})
	return s.Ref, s.URL, err
}

// Refund implements Payments.
func (c CoinsProvider) Refund(ctx context.Context, ref, currency string, amountMinor int64) error {
	return c.P.Refund(ctx, ref, currency, amountMinor)
}

// CoinsWebhooks hands provider webhooks the coins module does not know to
// the Shop. Webhooks for neither are logged and dropped.
func CoinsWebhooks(s Service) coins.OtherCheckouts {
	return func(ctx context.Context, provider string, e coins.ProviderEvent) error {
		err := s.HandlePayment(ctx, provider, PaymentEvent{ID: e.ID, Type: e.Type, Ref: e.Ref, Currency: e.Currency, AmountMinor: e.AmountMinor, Reason: e.Reason})
		if errors.Is(err, ErrUnknownCheckout) {
			slog.WarnContext(ctx, "payments: webhook for an unknown checkout", "provider", provider, "ref", e.Ref)
			return nil
		}
		return err
	}
}
