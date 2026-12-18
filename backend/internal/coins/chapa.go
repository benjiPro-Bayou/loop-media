package coins

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// ChapaProvider takes ETB (and USD) payments by card, telebirr, CBE Birr
// and other Ethiopian mobile money through Chapa's hosted checkout
// (ADR 0051, decision D1). Loop never sees card or wallet details.
//
// A webhook only tells Loop that something happened: before coins are
// credited, Confirm asks Chapa's verify endpoint for the transaction, so a
// leaked webhook secret alone cannot mint coins.
type ChapaProvider struct {
	// SecretKey is the merchant's secret API key (CHASECK-...).
	SecretKey string
	// WebhookSecret signs webhooks (x-chapa-signature: hex HMAC-SHA256 of
	// the body).
	WebhookSecret []byte
	// BaseURL is https://api.chapa.co unless testing.
	BaseURL string
	// CallbackURL is Loop's webhook URL; ReturnURL is where the payer lands
	// after paying (the app's coins or orders page).
	CallbackURL, ReturnURL string
	// HTTP is the client for Chapa's API; nil means a 15 s timeout client.
	HTTP *http.Client
}

// Chapa signature headers.
const (
	ChapaBodySignatureHeader = "X-Chapa-Signature"
	ChapaSignatureHeader     = "Chapa-Signature"
)

// Confirmer is a provider whose webhooks are checked against its API
// before a payment is credited.
type Confirmer interface {
	// Confirm returns the provider's current view of a checkout as an event:
	// EventCheckoutCompleted with the amount paid, EventCheckoutFailed, or
	// an error when the provider cannot say yet.
	Confirm(ctx context.Context, ref string) (ProviderEvent, error)
}

// Name implements Provider.
func (c ChapaProvider) Name() string { return "chapa" }

func (c ChapaProvider) base() string {
	if c.BaseURL == "" {
		return "https://api.chapa.co"
	}
	return strings.TrimRight(c.BaseURL, "/")
}

func (c ChapaProvider) client() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 15 * time.Second}
}

// minorDigits is the number of decimals of the currencies Loop prices in.
func minorDigits(currency string) int {
	switch currency {
	case "ETB", "USD", "EUR":
		return 2
	}
	return 2
}

// formatMinor turns 15900 ETB minor units into "159.00".
func formatMinor(currency string, minor int64) string {
	d := minorDigits(currency)
	return strconv.FormatFloat(float64(minor)/math.Pow10(d), 'f', d, 64)
}

// parseAmount reads an amount Chapa sends as a number or a string into
// minor units.
func parseAmount(currency string, raw json.RawMessage) (int64, error) {
	s := strings.Trim(strings.TrimSpace(string(raw)), `"`)
	if s == "" || s == "null" {
		return 0, errors.New("coins: chapa amount missing")
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f < 0 || math.IsInf(f, 0) || math.IsNaN(f) {
		return 0, fmt.Errorf("coins: chapa amount %q", s)
	}
	return int64(math.Round(f * math.Pow10(minorDigits(currency)))), nil
}

// TxRef is the tx_ref Loop gives Chapa for a purchase or order: letters,
// digits, dashes and underscores only, as Chapa requires.
func chapaTxRef(c Checkout) string { return "loop-" + c.PurchaseID.String() }

func (c ChapaProvider) do(ctx context.Context, method, path string, body []byte, contentType string, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, c.base()+path, bytes.NewReader(body)) // #nosec G704 -- operator-configured Chapa URL; refs are checked by validChapaRef and escaped
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.SecretKey)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	res, err := c.client().Do(req) // #nosec G704 -- request built above for the configured Chapa URL
	if err != nil {
		return fmt.Errorf("coins: chapa %s: %w", path, err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("coins: chapa %s: HTTP %d: %.200s", path, res.StatusCode, b)
	}
	return json.Unmarshal(b, out)
}

// CreateCheckout implements Provider.
func (c ChapaProvider) CreateCheckout(ctx context.Context, co Checkout) (CheckoutSession, error) {
	ref := chapaTxRef(co)
	title := "Loop coins"
	if co.Coins == 0 {
		title = "Loop Shop"
	}
	body, err := json.Marshal(map[string]any{
		"amount":       formatMinor(co.Currency, co.AmountMinor),
		"currency":     co.Currency,
		"tx_ref":       ref,
		"callback_url": c.CallbackURL,
		"return_url":   c.ReturnURL,
		"customization": map[string]string{
			"title":       title,
			"description": fmt.Sprintf("Purchase %s", co.PurchaseID),
		},
	})
	if err != nil {
		return CheckoutSession{}, err
	}
	var out struct {
		Status string `json:"status"`
		Data   struct {
			CheckoutURL string `json:"checkout_url"`
		} `json:"data"`
	}
	if err := c.do(ctx, http.MethodPost, "/v1/transaction/initialize", body, "application/json", &out); err != nil {
		return CheckoutSession{}, err
	}
	u, err := url.Parse(out.Data.CheckoutURL)
	if out.Status != "success" || err != nil || u.Scheme != "https" {
		return CheckoutSession{}, fmt.Errorf("coins: chapa gave no checkout page (status %q)", out.Status)
	}
	return CheckoutSession{Ref: ref, URL: u.String()}, nil
}

// Confirm implements Confirmer with Chapa's verify endpoint.
func (c ChapaProvider) Confirm(ctx context.Context, ref string) (ProviderEvent, error) {
	if !validChapaRef(ref) {
		return ProviderEvent{}, errors.New("coins: bad chapa tx_ref")
	}
	var out struct {
		Status string `json:"status"`
		Data   struct {
			Status   string          `json:"status"`
			Currency string          `json:"currency"`
			Amount   json.RawMessage `json:"amount"`
			TxRef    string          `json:"tx_ref"`
		} `json:"data"`
	}
	if err := c.do(ctx, http.MethodGet, "/v1/transaction/verify/"+url.PathEscape(ref), nil, "", &out); err != nil {
		return ProviderEvent{}, err
	}
	if out.Data.TxRef != "" && out.Data.TxRef != ref {
		return ProviderEvent{}, errors.New("coins: chapa verified another transaction")
	}
	switch strings.ToLower(out.Data.Status) {
	case "success":
		cur := strings.ToUpper(out.Data.Currency)
		amt, err := parseAmount(cur, out.Data.Amount)
		if err != nil {
			return ProviderEvent{}, err
		}
		return ProviderEvent{Type: EventCheckoutCompleted, Ref: ref, Currency: cur, AmountMinor: amt}, nil
	case "failed", "cancelled", "canceled", "expired":
		return ProviderEvent{Type: EventCheckoutFailed, Ref: ref, Reason: "payment_" + strings.ToLower(out.Data.Status)}, nil
	}
	return ProviderEvent{}, fmt.Errorf("coins: chapa transaction %s is %q", ref, out.Data.Status)
}

func validChapaRef(ref string) bool {
	if ref == "" || len(ref) > 100 {
		return false
	}
	for _, r := range ref {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.') {
			return false
		}
	}
	return true
}

// Refund implements Provider.
func (c ChapaProvider) Refund(ctx context.Context, ref, currency string, amountMinor int64) error {
	if !validChapaRef(ref) {
		return errors.New("coins: bad chapa tx_ref")
	}
	form := url.Values{"amount": {formatMinor(currency, amountMinor)}, "reason": {"Loop refund"}, "reference": {ref + "-refund-" + strconv.FormatInt(amountMinor, 10)}}
	var out struct {
		Status string `json:"status"`
	}
	if err := c.do(ctx, http.MethodPost, "/v1/refund/"+url.PathEscape(ref), []byte(form.Encode()), "application/x-www-form-urlencoded", &out); err != nil {
		return err
	}
	if out.Status != "success" {
		return fmt.Errorf("coins: chapa refund of %s: status %q", ref, out.Status)
	}
	return nil
}

// SignChapa returns the x-chapa-signature value for body.
func SignChapa(secret, body []byte) string {
	m := hmac.New(sha256.New, secret)
	m.Write(body)
	return hex.EncodeToString(m.Sum(nil))
}

// ParseWebhook implements Provider. Chapa's webhook carries no timestamp,
// so replays are stopped by the event id (tx_ref, event and status) and by
// Confirm, not by age.
func (c ChapaProvider) ParseWebhook(h http.Header, body []byte, _ time.Time) (ProviderEvent, error) {
	if len(c.WebhookSecret) == 0 {
		return ProviderEvent{}, ErrBadSignature
	}
	got := strings.ToLower(strings.TrimSpace(h.Get(ChapaBodySignatureHeader)))
	if got == "" || !hmac.Equal([]byte(got), []byte(SignChapa(c.WebhookSecret, body))) {
		return ProviderEvent{}, ErrBadSignature
	}
	var e struct {
		Event     string          `json:"event"`
		Type      string          `json:"type"`
		Status    string          `json:"status"`
		TxRef     string          `json:"tx_ref"`
		Reference string          `json:"reference"`
		Currency  string          `json:"currency"`
		Amount    json.RawMessage `json:"amount"`
	}
	if err := json.Unmarshal(body, &e); err != nil {
		return ProviderEvent{}, err
	}
	if !validChapaRef(e.TxRef) {
		return ProviderEvent{}, errors.New("coins: malformed chapa webhook")
	}
	ev := strings.ToLower(e.Event + " " + e.Type)
	status := strings.ToLower(e.Status)
	out := ProviderEvent{Ref: e.TxRef, Currency: strings.ToUpper(e.Currency)}
	switch {
	case strings.Contains(ev, "chargeback") || strings.Contains(ev, "reversal") || strings.Contains(ev, "reversed"):
		out.Type = EventChargeDisputed
	case strings.Contains(ev, "refund") || status == "refunded":
		out.Type = EventChargeRefunded
	case status == "success":
		out.Type = EventCheckoutCompleted
	case status == "failed" || status == "cancelled" || status == "canceled" || status == "expired":
		out.Type, out.Reason = EventCheckoutFailed, "payment_"+status
	default:
		return ProviderEvent{}, fmt.Errorf("coins: chapa webhook with event %q status %q", e.Event, e.Status)
	}
	if len(e.Amount) > 0 {
		amt, err := parseAmount(out.Currency, e.Amount)
		if err != nil {
			return ProviderEvent{}, err
		}
		out.AmountMinor = amt
	}
	out.ID = "chapa:" + e.TxRef + ":" + out.Type
	if e.Reference != "" && (out.Type == EventChargeRefunded || out.Type == EventChargeDisputed) {
		out.ID += ":" + e.Reference
	}
	return out, nil
}
