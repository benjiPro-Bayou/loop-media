package coins

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// fakeChapa answers the three Chapa endpoints Loop calls.
func fakeChapa(t *testing.T, verifyStatus string, verifyAmount any) (*httptest.Server, *[]string) {
	t.Helper()
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		if r.Header.Get("Authorization") != "Bearer CHASECK_TEST-x" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/v1/transaction/initialize":
			var in map[string]any
			_ = json.NewDecoder(r.Body).Decode(&in)
			if in["amount"] != "159.00" || in["currency"] != "ETB" || !strings.HasPrefix(in["tx_ref"].(string), "loop-") {
				t.Errorf("initialize body %v", in)
			}
			_, _ = io.WriteString(w, `{"message":"Hosted Link","status":"success","data":{"checkout_url":"https://checkout.chapa.co/checkout/payment/abc"}}`)
		case strings.HasPrefix(r.URL.Path, "/v1/transaction/verify/"):
			ref := strings.TrimPrefix(r.URL.Path, "/v1/transaction/verify/")
			b, _ := json.Marshal(map[string]any{"status": "success", "data": map[string]any{"status": verifyStatus, "currency": "ETB", "amount": verifyAmount, "tx_ref": ref}})
			_, _ = w.Write(b)
		case strings.HasPrefix(r.URL.Path, "/v1/refund/"):
			_ = r.ParseForm()
			if r.PostForm.Get("amount") != "79.50" {
				t.Errorf("refund amount %q", r.PostForm.Get("amount"))
			}
			_, _ = io.WriteString(w, `{"status":"success","message":"Refund queued"}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

func TestChapaCheckoutConfirmRefund(t *testing.T) {
	srv, calls := fakeChapa(t, "success", "159.00")
	p := ChapaProvider{SecretKey: "CHASECK_TEST-x", BaseURL: srv.URL, CallbackURL: "https://loop.example/webhooks/payments/chapa", ReturnURL: "https://loop.example/coins"}
	ctx := context.Background()
	id := uuid.New()
	s, err := p.CreateCheckout(ctx, Checkout{PurchaseID: id, Coins: 1400, Currency: "ETB", AmountMinor: 15900})
	if err != nil {
		t.Fatal(err)
	}
	if s.Ref != "loop-"+id.String() || s.URL != "https://checkout.chapa.co/checkout/payment/abc" {
		t.Fatalf("session %+v", s)
	}
	e, err := p.Confirm(ctx, s.Ref)
	if err != nil || e.Type != EventCheckoutCompleted || e.Currency != "ETB" || e.AmountMinor != 15900 {
		t.Fatalf("confirm %+v %v", e, err)
	}
	if err := p.Refund(ctx, s.Ref, "ETB", 7950); err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 3 {
		t.Fatalf("calls %v", *calls)
	}
	if _, err := p.Confirm(ctx, "../etc/passwd"); err == nil {
		t.Fatal("a ref with a path must be refused")
	}
	// A transaction still pending is not confirmed either way.
	pending, _ := fakeChapa(t, "pending", 159)
	if _, err := (ChapaProvider{SecretKey: "CHASECK_TEST-x", BaseURL: pending.URL}).Confirm(ctx, s.Ref); err == nil {
		t.Fatal("pending must not confirm")
	}
	failed, _ := fakeChapa(t, "failed", 159)
	if e, err := (ChapaProvider{SecretKey: "CHASECK_TEST-x", BaseURL: failed.URL}).Confirm(ctx, s.Ref); err != nil || e.Type != EventCheckoutFailed {
		t.Fatalf("failed confirm %+v %v", e, err)
	}
}

func TestChapaWebhook(t *testing.T) {
	secret := []byte("whsec")
	p := ChapaProvider{WebhookSecret: secret}
	body := []byte(`{"event":"charge.success","status":"success","tx_ref":"loop-1","currency":"ETB","amount":"159.00","reference":"APabc"}`)
	h := http.Header{}
	h.Set(ChapaBodySignatureHeader, SignChapa(secret, body))
	e, err := p.ParseWebhook(h, body, time.Now())
	if err != nil || e.Type != EventCheckoutCompleted || e.AmountMinor != 15900 || e.ID != "chapa:loop-1:checkout.completed" {
		t.Fatalf("event %+v %v", e, err)
	}
	h.Set(ChapaBodySignatureHeader, SignChapa([]byte("other"), body))
	if _, err := p.ParseWebhook(h, body, time.Now()); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("wrong secret: %v", err)
	}
	refund := []byte(`{"event":"charge.refunded","status":"refunded","tx_ref":"loop-1","currency":"ETB","amount":79.5,"reference":"RF1"}`)
	h.Set(ChapaBodySignatureHeader, SignChapa(secret, refund))
	if e, err := p.ParseWebhook(h, refund, time.Now()); err != nil || e.Type != EventChargeRefunded || e.AmountMinor != 7950 || e.ID != "chapa:loop-1:charge.refunded:RF1" {
		t.Fatalf("refund %+v %v", e, err)
	}
	if _, err := (ChapaProvider{}).ParseWebhook(h, refund, time.Now()); !errors.Is(err, ErrBadSignature) {
		t.Fatal("no secret must refuse every webhook")
	}
}

type recordingService struct {
	Service
	got []ProviderEvent
}

func (r *recordingService) HandleProviderEvent(_ context.Context, _ string, e ProviderEvent) error {
	r.got = append(r.got, e)
	return nil
}

// The webhook handler credits what Chapa's API confirms, not what the
// webhook claims.
func TestWebhookHandlerConfirms(t *testing.T) {
	srv, _ := fakeChapa(t, "success", "99.00")
	secret := []byte("whsec")
	p := ChapaProvider{SecretKey: "CHASECK_TEST-x", BaseURL: srv.URL, WebhookSecret: secret}
	svc := &recordingService{}
	mux := http.NewServeMux()
	mux.Handle("POST "+WebhookPath, WebhookHandler(svc, p))
	body := []byte(`{"event":"charge.success","status":"success","tx_ref":"loop-2","currency":"ETB","amount":"159.00"}`)
	req := httptest.NewRequest(http.MethodPost, "/webhooks/payments/chapa", bytes.NewReader(body))
	req.Header.Set(ChapaBodySignatureHeader, SignChapa(secret, body))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusNoContent || len(svc.got) != 1 || svc.got[0].AmountMinor != 9900 {
		t.Fatalf("code %d events %+v", w.Code, svc.got)
	}
	down := ChapaProvider{SecretKey: "wrong", BaseURL: srv.URL, WebhookSecret: secret}
	mux2 := http.NewServeMux()
	mux2.Handle("POST "+WebhookPath, WebhookHandler(svc, down))
	req = httptest.NewRequest(http.MethodPost, "/webhooks/payments/chapa", bytes.NewReader(body))
	req.Header.Set(ChapaBodySignatureHeader, SignChapa(secret, body))
	w = httptest.NewRecorder()
	mux2.ServeHTTP(w, req)
	if w.Code != http.StatusServiceUnavailable || len(svc.got) != 1 {
		t.Fatalf("unconfirmed: code %d events %d", w.Code, len(svc.got))
	}
}
