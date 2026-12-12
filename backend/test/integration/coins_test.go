package integration

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/coins"
)

// fakePay is the test payment provider (ADR 0034); tests sign its
// webhooks with the shared secret, as a real provider would.
var fakePay = coins.FakeProvider{Secret: []byte("test-pay-secret"), CheckoutURL: "https://pay.example.test/checkout"}

// The seeded 1,400-coin USD and ETB packs (coins migration 00001).
var (
	pack1400USD = uuid.MustParse("7c0a0001-0000-4000-8000-000000001400")
	pack1400ETB = uuid.MustParse("7c0a0002-0000-4000-8000-000000001400")
)

// payWebhook posts a signed fake-provider webhook and returns the status.
func payWebhook(t *testing.T, event map[string]any, signedAt time.Time, secret []byte) int {
	t.Helper()
	body, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	r, err := http.NewRequest("POST", server.URL+"/webhooks/payments/fake", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set(coins.FakeSignatureHeader, coins.SignFake(secret, body, signedAt))
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func paidEvent(ref, currency string, amount int64) map[string]any {
	return map[string]any{"id": "evt_" + uuid.NewString(), "type": coins.EventCheckoutCompleted, "ref": ref,
		"amount": map[string]any{"currency": currency, "minor_units": amount}}
}

func startPurchase(t *testing.T, u *user, pack uuid.UUID) api.CoinPurchase {
	t.Helper()
	r := do(t, req{method: "POST", path: "/v1/coins/purchases", as: u, idem: uuid.NewString(), body: map[string]any{"pack_id": pack}})
	expect(t, r, 201)
	var p api.CoinPurchase
	r.json(t, &p)
	return p
}

func wallet(t *testing.T, u *user) int64 {
	t.Helper()
	r := do(t, req{method: "GET", path: "/v1/coins/wallet", as: u})
	expect(t, r, 200)
	var w api.CoinWallet
	r.json(t, &w)
	return w.Coins
}

// buyCoins buys a seeded pack through the fake provider (for gift tests).
func buyCoins(t *testing.T, u *user, pack uuid.UUID) api.CoinPurchase {
	t.Helper()
	p := startPurchase(t, u, pack)
	if st := payWebhook(t, paidEvent("fake_"+p.Id.String(), p.Price.Currency, p.Price.MinorUnits), time.Now(), fakePay.Secret); st != 204 {
		t.Fatalf("webhook status %d", st)
	}
	return p
}

func TestCoinPacks(t *testing.T) {
	u := newUser(t)
	expect(t, do(t, req{method: "GET", path: "/v1/coins/packs"}), 401)
	r := do(t, req{method: "GET", path: "/v1/coins/packs?currency=ETB", as: &u})
	expect(t, r, 200)
	var list api.CoinPackList
	r.json(t, &list)
	if len(list.Items) < 6 || list.Items[0].Price.Currency != "ETB" || list.Items[0].Coins != 70 || list.Items[0].Price.MinorUnits != 15900 {
		t.Fatalf("ETB packs = %+v", list.Items)
	}
	expect(t, do(t, req{method: "GET", path: "/v1/coins/packs?currency=usd", as: &u}), 400)

	// Finance manages the price list: maker needs MFA; one active pack per size.
	plainFinance := newUser(t, withRoles("finance"))
	fin := newUser(t, withRoles("finance"), withMFA(time.Minute))
	body := map[string]any{"coins": 12345, "price": map[string]any{"currency": "ETB", "minor_units": 2_000_000}}
	expect(t, do(t, req{method: "POST", path: "/v1/finance/coin-packs", as: &u, idem: uuid.NewString(), body: body}), 403)
	expect(t, do(t, req{method: "POST", path: "/v1/finance/coin-packs", as: &plainFinance, idem: uuid.NewString(), body: body}), 403)
	r = do(t, req{method: "POST", path: "/v1/finance/coin-packs", as: &fin, idem: uuid.NewString(), body: body})
	expect(t, r, 201)
	var pack api.CoinPack
	r.json(t, &pack)
	expect(t, do(t, req{method: "POST", path: "/v1/finance/coin-packs", as: &fin, idem: uuid.NewString(), body: body}), 409)
	expect(t, do(t, req{method: "POST", path: "/v1/finance/coin-packs", as: &fin, idem: uuid.NewString(),
		body: map[string]any{"coins": 10, "price": map[string]any{"currency": "XLC", "minor_units": 1}}}), 400)

	r = do(t, req{method: "POST", path: "/v1/finance/coin-packs/" + pack.Id.String() + "/retire", as: &fin, idem: uuid.NewString()})
	expect(t, r, 200)
	r.json(t, &pack)
	if pack.Active {
		t.Fatal("pack still active")
	}
	expect(t, do(t, req{method: "POST", path: "/v1/coins/purchases", as: &u, idem: uuid.NewString(), body: map[string]any{"pack_id": pack.Id}}), 422)
	expect(t, do(t, req{method: "POST", path: "/v1/coins/purchases", as: &u, idem: uuid.NewString(), body: map[string]any{"pack_id": uuid.New()}}), 404)
	if n := auditCount(t, "coin_pack.retired", pack.Id); n != 1 {
		t.Fatalf("retire audit rows = %d", n)
	}
}

func TestCoinPurchaseThroughProvider(t *testing.T) {
	buyer := newUser(t)
	other := newUser(t)

	p := startPurchase(t, &buyer, pack1400ETB)
	if p.Status != api.CoinPurchaseStatusPending || p.Coins != 1400 || p.Price.Currency != "ETB" || p.Provider != "fake" ||
		p.CheckoutUrl == nil || !bytes.Contains([]byte(*p.CheckoutUrl), []byte("ref=fake_"+p.Id.String())) {
		t.Fatalf("purchase = %+v", p)
	}
	expect(t, do(t, req{method: "GET", path: "/v1/coins/purchases/" + p.Id.String(), as: &other}), 404)
	if w := wallet(t, &buyer); w != 0 {
		t.Fatalf("wallet before payment = %d", w)
	}

	ref := "fake_" + p.Id.String()
	// Bad signature, stale signature, unknown provider: nothing happens.
	if st := payWebhook(t, paidEvent(ref, "ETB", 319900), time.Now(), []byte("wrong")); st != 401 {
		t.Fatalf("bad signature status %d", st)
	}
	if st := payWebhook(t, paidEvent(ref, "ETB", 319900), time.Now().Add(-10*time.Minute), fakePay.Secret); st != 401 {
		t.Fatalf("stale signature status %d", st)
	}
	r, _ := http.Post(server.URL+"/webhooks/payments/nope", "application/json", bytes.NewReader([]byte("{}")))
	if r.StatusCode != 404 {
		t.Fatalf("unknown provider status %d", r.StatusCode)
	}
	r.Body.Close()

	ev := paidEvent(ref, "ETB", 319900)
	if st := payWebhook(t, ev, time.Now(), fakePay.Secret); st != 204 {
		t.Fatalf("webhook status %d", st)
	}
	// A replay, and a second event for a completed purchase, change nothing.
	if st := payWebhook(t, ev, time.Now(), fakePay.Secret); st != 204 {
		t.Fatalf("replay status %d", st)
	}
	if st := payWebhook(t, paidEvent(ref, "ETB", 319900), time.Now(), fakePay.Secret); st != 204 {
		t.Fatalf("second event status %d", st)
	}
	if w := wallet(t, &buyer); w != 1400 {
		t.Fatalf("wallet = %d, want 1400", w)
	}
	rr := do(t, req{method: "GET", path: "/v1/coins/purchases/" + p.Id.String(), as: &buyer})
	expect(t, rr, 200)
	rr.json(t, &p)
	if p.Status != api.CoinPurchaseStatusCompleted || p.CheckoutUrl != nil || p.CompletedAt == nil {
		t.Fatalf("completed purchase = %+v", p)
	}
	rr = do(t, req{method: "GET", path: "/v1/coins/wallet/transactions", as: &buyer})
	expect(t, rr, 200)
	var hist api.CoinTransactionPage
	rr.json(t, &hist)
	if len(hist.Items) != 1 || hist.Items[0].Kind != api.CoinTransactionKindPurchase || hist.Items[0].Coins != 1400 || hist.Items[0].Reference != p.Id {
		t.Fatalf("history = %+v", hist.Items)
	}

	// A payment for the wrong amount never credits coins.
	q := startPurchase(t, &buyer, pack1400USD)
	if st := payWebhook(t, paidEvent("fake_"+q.Id.String(), "USD", 1), time.Now(), fakePay.Secret); st != 204 {
		t.Fatalf("mismatch webhook status %d", st)
	}
	rr = do(t, req{method: "GET", path: "/v1/coins/purchases/" + q.Id.String(), as: &buyer})
	rr.json(t, &q)
	if q.Status != api.CoinPurchaseStatusFailed || q.FailureReason == nil || *q.FailureReason != "amount_mismatch" {
		t.Fatalf("mismatched purchase = %+v", q)
	}
	// A failed payment.
	f := startPurchase(t, &buyer, pack1400USD)
	if st := payWebhook(t, map[string]any{"id": "evt_" + uuid.NewString(), "type": coins.EventCheckoutFailed, "ref": "fake_" + f.Id.String(),
		"amount": map[string]any{"currency": "USD", "minor_units": 1999}, "reason": "card_declined"}, time.Now(), fakePay.Secret); st != 204 {
		t.Fatalf("failed webhook status %d", st)
	}
	if w := wallet(t, &buyer); w != 1400 {
		t.Fatalf("wallet after failures = %d", w)
	}

	// The ledger: coins and money each balance in their own entry.
	var coinsPosted, moneyPosted int64
	if err := pool.QueryRow(t.Context(), `SELECT
		COALESCE(sum(p.amount_minor) FILTER (WHERE a.code = 'coin_wallet'), 0),
		COALESCE(sum(p.amount_minor) FILTER (WHERE a.code = 'coin_liability'), 0)
		FROM payments.postings p JOIN payments.accounts a ON a.id = p.account_id
		JOIN payments.journal_entries j ON j.id = p.journal_entry_id
		WHERE j.reference = $1`, p.Id).Scan(&coinsPosted, &moneyPosted); err != nil {
		t.Fatal(err)
	}
	if coinsPosted != -1400 || moneyPosted != -319900 {
		t.Fatalf("ledger coins %d money %d", coinsPosted, moneyPosted)
	}

	// Finance sees the sale.
	fin := newUser(t, withRoles("finance"), withMFA(time.Minute))
	expect(t, do(t, req{method: "GET", path: "/v1/finance/coins", as: &buyer}), 403)
	rr = do(t, req{method: "GET", path: "/v1/finance/coins", as: &fin})
	expect(t, rr, 200)
	var sum api.CoinsSummary
	rr.json(t, &sum)
	var etb *api.CoinCurrencySales
	for i := range sum.Currencies {
		if sum.Currencies[i].Currency == "ETB" {
			etb = &sum.Currencies[i]
		}
	}
	if etb == nil || etb.Purchases < 1 || etb.CoinsSold < 1400 || etb.Gross < 319900 || etb.Unspent < 319900 || sum.CoinsOutstanding < 1400 || sum.Wallets < 1 {
		t.Fatalf("summary = %+v", sum)
	}
}

func TestCoinPurchaseIsForAdults(t *testing.T) {
	minor := newUser(t, withBirthdate(time.Now().AddDate(-16, 0, 0).Format("2006-01-02")))
	unknown := newUser(t, withBirthdate(""))
	for _, u := range []*user{&minor, &unknown} {
		r := do(t, req{method: "POST", path: "/v1/coins/purchases", as: u, idem: uuid.NewString(), body: map[string]any{"pack_id": pack1400USD}})
		expect(t, r, 422)
		if p := r.problem(t); p.Type != "https://loop.example/problems/coins-age" && !bytes.HasSuffix([]byte(p.Type), []byte("coins-age")) {
			t.Fatalf("problem = %+v", p)
		}
	}
}

func auditCount(t *testing.T, action string, subject uuid.UUID) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM audit.events WHERE action = $1 AND subject_id = $2`, action, subject).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
