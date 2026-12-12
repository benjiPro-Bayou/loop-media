package coins

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Provider is a payment provider that sells coin packs through a hosted
// checkout (ADR 0034). Loop never sees card details: the user pays on the
// provider's page, and the provider tells Loop the result with a signed
// webhook. Adding a real provider means one more implementation.
type Provider interface {
	// Name is the provider's key in URLs and in the purchases table.
	Name() string
	// CreateCheckout starts a hosted checkout for one purchase.
	CreateCheckout(ctx context.Context, c Checkout) (CheckoutSession, error)
	// ParseWebhook checks a webhook's signature and decodes it. A bad or
	// stale signature returns ErrBadSignature.
	ParseWebhook(h http.Header, body []byte, now time.Time) (ProviderEvent, error)
	// Refund pays back a completed checkout, fully or in part. The Shop
	// uses it for cancelled orders and returns (ADR 0038).
	Refund(ctx context.Context, ref, currency string, amountMinor int64) error
}

// Checkout is what a provider needs to take a payment.
type Checkout struct {
	PurchaseID  uuid.UUID
	UserID      uuid.UUID
	Coins       int64
	Currency    string
	AmountMinor int64
}

// CheckoutSession is a started checkout: the provider's reference for it
// and the page the user pays on.
type CheckoutSession struct {
	Ref string
	URL string
}

// Provider event types.
const (
	EventCheckoutCompleted = "checkout.completed"
	EventCheckoutFailed    = "checkout.failed"
	// EventChargeRefunded: the provider refunded a paid checkout.
	EventChargeRefunded = "charge.refunded"
	// EventChargeDisputed: the buyer's bank took the payment back
	// (a chargeback the provider lost).
	EventChargeDisputed = "charge.disputed"
)

// ProviderEvent is a webhook from a provider about one checkout.
type ProviderEvent struct {
	// ID is unique per event; a replayed event is ignored.
	ID          string
	Type        string
	Ref         string
	Currency    string
	AmountMinor int64
	Reason      string
}

// ErrBadSignature: the webhook is not from the provider, or too old.
var ErrBadSignature = errors.New("coins: bad webhook signature")

// FakeProvider stands in for a real provider in development, CI and test
// builds (ADR 0034). Its checkout page is cmd/dev-pay or nothing at all;
// tests sign webhooks with the shared secret, like a provider would.
//
// Signature header: Loop-Signature: t=<unix seconds>,v1=<hex HMAC-SHA256
// of "<t>.<body>">, accepted for SignatureTolerance.
type FakeProvider struct {
	Secret      []byte
	CheckoutURL string
}

// FakeSignatureHeader carries the fake provider's webhook signature.
const FakeSignatureHeader = "Loop-Signature"

// SignatureTolerance is how old a signed webhook may be.
const SignatureTolerance = 5 * time.Minute

// Name implements Provider.
func (f FakeProvider) Name() string { return "fake" }

// Refund implements Provider. The fake provider moves no money, so a
// refund always succeeds and sends no webhook.
func (f FakeProvider) Refund(context.Context, string, string, int64) error { return nil }

// CreateCheckout implements Provider.
func (f FakeProvider) CreateCheckout(_ context.Context, c Checkout) (CheckoutSession, error) {
	ref := "fake_" + c.PurchaseID.String()
	u := f.CheckoutURL
	if u == "" {
		return CheckoutSession{Ref: ref}, nil
	}
	q := url.Values{"ref": {ref}, "currency": {c.Currency}, "amount": {strconv.FormatInt(c.AmountMinor, 10)}, "coins": {strconv.FormatInt(c.Coins, 10)}}
	sep := "?"
	if strings.Contains(u, "?") {
		sep = "&"
	}
	return CheckoutSession{Ref: ref, URL: u + sep + q.Encode()}, nil
}

type fakeEvent struct {
	ID     string `json:"id"`
	Type   string `json:"type"`
	Ref    string `json:"ref"`
	Amount struct {
		Currency   string `json:"currency"`
		MinorUnits int64  `json:"minor_units"`
	} `json:"amount"`
	Reason string `json:"reason,omitempty"`
}

// SignFake returns the fake provider's signature header value for body.
func SignFake(secret, body []byte, at time.Time) string {
	t := strconv.FormatInt(at.Unix(), 10)
	m := hmac.New(sha256.New, secret)
	m.Write([]byte(t + "."))
	m.Write(body)
	return "t=" + t + ",v1=" + hex.EncodeToString(m.Sum(nil))
}

// ParseWebhook implements Provider.
func (f FakeProvider) ParseWebhook(h http.Header, body []byte, now time.Time) (ProviderEvent, error) {
	if len(f.Secret) == 0 {
		return ProviderEvent{}, ErrBadSignature
	}
	var ts, sig string
	for _, part := range strings.Split(h.Get(FakeSignatureHeader), ",") {
		k, v, _ := strings.Cut(strings.TrimSpace(part), "=")
		switch k {
		case "t":
			ts = v
		case "v1":
			sig = v
		}
	}
	sec, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return ProviderEvent{}, ErrBadSignature
	}
	at := time.Unix(sec, 0)
	if now.Sub(at) > SignatureTolerance || at.Sub(now) > SignatureTolerance {
		return ProviderEvent{}, ErrBadSignature
	}
	want := SignFake(f.Secret, body, at)
	if !hmac.Equal([]byte(want), []byte("t="+ts+",v1="+sig)) {
		return ProviderEvent{}, ErrBadSignature
	}
	var e fakeEvent
	if err := json.Unmarshal(body, &e); err != nil {
		return ProviderEvent{}, err
	}
	if e.ID == "" || e.Ref == "" || !knownEvent(e.Type) {
		return ProviderEvent{}, errors.New("coins: malformed webhook")
	}
	return ProviderEvent{ID: e.ID, Type: e.Type, Ref: e.Ref, Currency: e.Amount.Currency, AmountMinor: e.Amount.MinorUnits, Reason: e.Reason}, nil
}

func knownEvent(t string) bool {
	switch t {
	case EventCheckoutCompleted, EventCheckoutFailed, EventChargeRefunded, EventChargeDisputed:
		return true
	}
	return false
}
