// Command dev-pay is the checkout page of the fake payment provider (ADR
// 0034), for the development stack and test builds only. core-api sends
// buyers to /checkout?ref=...&currency=...&amount=...&coins=...; the page
// shows the price with Pay and Decline buttons, and posts the result to
// core-api as a signed webhook, as a real provider would. No money moves
// and no card details are asked for. It is built only into the
// loop/dev-pay image and is never part of a deployment.
//
//	LOOP_DEV_PAY_SECRET_FILE=/run/secrets/webhook-secret \
//	LOOP_DEV_PAY_WEBHOOK_URL=http://core-api:8080/webhooks/payments/fake dev-pay   # :4005
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/internal/coins"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/secrets"
)

var (
	refPattern      = regexp.MustCompile(`^fake_[0-9a-f-]{36}$`)
	currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)
)

var page = template.Must(template.New("checkout").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Test checkout</title>
<style>
body{margin:0;background:#0f0e0d;color:#f4f2ee;font:16px system-ui,sans-serif;display:grid;place-items:center;min-height:100vh}
main{background:#1a1917;border-radius:16px;padding:28px;max-width:360px;width:calc(100% - 32px)}
h1{font-size:20px;margin:0 0 4px}p{color:#9a968d;margin:0 0 20px}
.price{font-size:32px;font-weight:700;margin:12px 0 24px}
button{width:100%;padding:14px;border:0;border-radius:12px;font-size:16px;font-weight:600;margin-top:8px;cursor:pointer}
.pay{background:oklch(0.9 0.19 124);color:#0f0e0d}.decline{background:#2a2825;color:#f4f2ee}
.note{font-size:13px;margin-top:16px}
</style></head><body><main>
{{if .Done}}<h1>{{.Done}}</h1><p>You can close this page and go back to Loop.</p>
{{else}}<h1>Test checkout</h1><p>{{if .Coins}}{{.Coins}} Loop coins{{else}}Shop order{{end}}</p>
<div class="price">{{.Price}} {{.Currency}}</div>
<form method="post" action="/pay"><input type="hidden" name="ref" value="{{.Ref}}"><input type="hidden" name="currency" value="{{.Currency}}">
<input type="hidden" name="amount" value="{{.Amount}}">
<button class="pay" name="result" value="paid">Pay (test)</button>
<button class="decline" name="result" value="declined">Decline</button></form>
<p class="note">Development only. No money moves and no card is asked for.</p>{{end}}
</main></body></html>`))

type view struct {
	Ref, Currency, Price, Done string
	Amount, Coins              int64
}

func main() {
	secret, err := secrets.ReadFile(os.Getenv("LOOP_DEV_PAY_SECRET_FILE"))
	if err != nil {
		slog.Error("dev-pay: read secret", "err", err)
		os.Exit(1)
	}
	key := []byte(secret)
	webhook := os.Getenv("LOOP_DEV_PAY_WEBHOOK_URL")
	client := &http.Client{Timeout: 10 * time.Second}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /checkout", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		amount, err1 := strconv.ParseInt(q.Get("amount"), 10, 64)
		n, err2 := strconv.ParseInt(q.Get("coins"), 10, 64)
		if !refPattern.MatchString(q.Get("ref")) || !currencyPattern.MatchString(q.Get("currency")) || err1 != nil || err2 != nil || amount < 1 {
			http.Error(w, "bad checkout link", http.StatusBadRequest)
			return
		}
		render(w, view{Ref: q.Get("ref"), Currency: q.Get("currency"), Amount: amount, Coins: n, Price: major(amount)})
	})
	mux.HandleFunc("POST /pay", func(w http.ResponseWriter, r *http.Request) {
		ref, cur := r.FormValue("ref"), r.FormValue("currency")
		amount, err := strconv.ParseInt(r.FormValue("amount"), 10, 64)
		if !refPattern.MatchString(ref) || !currencyPattern.MatchString(cur) || err != nil {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		ev := map[string]any{"id": "evt_" + uuid.NewString(), "ref": ref, "amount": map[string]any{"currency": cur, "minor_units": amount}}
		done := "Payment accepted"
		if r.FormValue("result") == "paid" {
			ev["type"] = coins.EventCheckoutCompleted
		} else {
			ev["type"], ev["reason"], done = coins.EventCheckoutFailed, "declined", "Payment declined"
		}
		body, _ := json.Marshal(ev)
		req, _ := http.NewRequestWithContext(r.Context(), http.MethodPost, webhook, bytes.NewReader(body)) // #nosec G704 -- the webhook URL is fixed configuration, not user input
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(coins.FakeSignatureHeader, coins.SignFake(key, body, time.Now()))
		resp, err := client.Do(req) // #nosec G704 -- the webhook URL is fixed configuration, not user input
		if err != nil {
			http.Error(w, "core-api did not answer", http.StatusBadGateway)
			return
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusNoContent {
			http.Error(w, fmt.Sprintf("core-api answered %d", resp.StatusCode), http.StatusBadGateway)
			return
		}
		render(w, view{Done: done})
	})
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })

	srv := &http.Server{Addr: ":4005", Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	slog.Info("dev-pay listening", "addr", srv.Addr)
	if err := srv.ListenAndServe(); err != nil {
		slog.Error("dev-pay", "err", err)
		os.Exit(1)
	}
}

func render(w http.ResponseWriter, v view) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'")
	if err := page.Execute(w, v); err != nil {
		slog.Error("dev-pay: render", "err", err)
	}
}

// major formats minor units with two decimals (every currency on the
// starting price list, USD and ETB, has two).
func major(minor int64) string {
	s := strconv.FormatInt(minor/100, 10)
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	return fmt.Sprintf("%s.%02d", b.String(), minor%100)
}
