package integration

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/coins"
)

// fakePlay stands in for the Google Play Developer API (ADR 0051).
var fakePlay = &playFake{purchases: map[string]*coins.PlayPurchase{}, consumed: map[string]int{}}

type playFake struct {
	mu        sync.Mutex
	purchases map[string]*coins.PlayPurchase
	consumed  map[string]int
	voided    []coins.PlayVoided
	down      bool
}

func (f *playFake) Get(_ context.Context, _, token string) (coins.PlayPurchase, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.down {
		return coins.PlayPurchase{}, context.DeadlineExceeded
	}
	p, ok := f.purchases[token]
	if !ok {
		return coins.PlayPurchase{}, &coins.PlayHTTPError{Status: 404}
	}
	return *p, nil
}

func (f *playFake) Consume(_ context.Context, _, token string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.down {
		return context.DeadlineExceeded
	}
	f.consumed[token]++
	f.purchases[token].ConsumptionState = 1
	return nil
}

func (f *playFake) Voided(context.Context, time.Time) ([]coins.PlayVoided, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]coins.PlayVoided(nil), f.voided...), nil
}

// playBuy records a Play purchase made by u (or for someone else's account).
func playBuy(u *user, state int) string {
	tok := "tok." + uuid.NewString()
	fakePlay.mu.Lock()
	defer fakePlay.mu.Unlock()
	fakePlay.purchases[tok] = &coins.PlayPurchase{OrderID: "GPA." + uuid.NewString(), PurchaseState: state, AccountID: coins.PlayAccountID(u.ID)}
	return tok
}

func redeem(t *testing.T, u *user, product, token string, want int) api.CoinPurchase {
	t.Helper()
	r := do(t, req{method: "POST", path: "/v1/coins/play-purchases", as: u, body: map[string]any{"product_id": product, "purchase_token": token}})
	expect(t, r, want)
	var p api.CoinPurchase
	if want == 200 {
		r.json(t, &p)
	}
	return p
}

func TestPlayPurchaseRedeemsOnce(t *testing.T) {
	buyer := newUser(t)
	r := do(t, req{method: "GET", path: "/v1/coins/packs", as: &buyer})
	expect(t, r, 200)
	var packs api.CoinPackList
	r.json(t, &packs)
	for _, pk := range packs.Items {
		want := ""
		if pk.Price.Currency == "USD" {
			want = coins.PlayProductID(pk.Coins)
		}
		if got := pk.PlayProductId; (got == nil) != (want == "") || (got != nil && *got != want) {
			t.Fatalf("pack %d %s play_product_id = %v", pk.Coins, pk.Price.Currency, got)
		}
	}
	tok := playBuy(&buyer, 0)
	p := redeem(t, &buyer, "coins_1400", tok, 200)
	if p.Status != api.CoinPurchaseStatusCompleted || p.Coins != 1400 || p.Provider != coins.PlayProvider || p.Price.Currency != "USD" || p.Price.MinorUnits != 1999 {
		t.Fatalf("purchase = %+v", p)
	}
	if w := wallet(t, &buyer); w != 1400 {
		t.Fatalf("wallet = %d", w)
	}
	// The app retrying after a lost answer gets the same purchase, no
	// second credit, and the purchase consumed again.
	again := redeem(t, &buyer, "coins_1400", tok, 200)
	if again.Id != p.Id || wallet(t, &buyer) != 1400 {
		t.Fatalf("retry = %+v, wallet %d", again, wallet(t, &buyer))
	}
	fakePlay.mu.Lock()
	n := fakePlay.consumed[tok]
	fakePlay.mu.Unlock()
	if n != 2 {
		t.Fatalf("consumed %d times", n)
	}
	// Someone else cannot redeem the token.
	other := newUser(t)
	redeem(t, &other, "coins_1400", tok, 403)
}

func TestPlayPurchaseRefusals(t *testing.T) {
	buyer := newUser(t)
	other := newUser(t)
	redeem(t, &buyer, "coins_1400", playBuy(&other, 0), 403)    // bought for another account
	redeem(t, &buyer, "coins_1400", playBuy(&buyer, 2), 409)    // payment pending
	redeem(t, &buyer, "coins_1400", playBuy(&buyer, 1), 422)    // cancelled
	redeem(t, &buyer, "coins_1400", "tok.unknown-token-x", 422) // Google does not know it
	redeem(t, &buyer, "coins_1234", playBuy(&buyer, 0), 422)    // no such pack
	redeem(t, &buyer, "gems_1400", playBuy(&buyer, 0), 400)     // not a coin product

	minor := newUser(t, withBirthdate(time.Now().AddDate(-16, 0, 0).Format("2006-01-02")))
	redeem(t, &minor, "coins_1400", playBuy(&minor, 0), 422)

	fakePlay.mu.Lock()
	fakePlay.down = true
	fakePlay.mu.Unlock()
	defer func() { fakePlay.mu.Lock(); fakePlay.down = false; fakePlay.mu.Unlock() }()
	redeem(t, &buyer, "coins_1400", playBuy(&buyer, 0), 503)
	if w := wallet(t, &buyer); w != 0 {
		t.Fatalf("wallet = %d", w)
	}
}

func TestPlayVoidedReversesPurchase(t *testing.T) {
	refunded, chargedBack := newUser(t), newUser(t)
	t1, t2 := playBuy(&refunded, 0), playBuy(&chargedBack, 0)
	p1 := redeem(t, &refunded, "coins_700", t1, 200)
	p2 := redeem(t, &chargedBack, "coins_700", t2, 200)
	fakePlay.mu.Lock()
	fakePlay.voided = append(fakePlay.voided, coins.PlayVoided{Token: t1, Reason: 0}, coins.PlayVoided{Token: t2, Reason: 7},
		coins.PlayVoided{Token: "tok.never-redeemed-here"})
	fakePlay.mu.Unlock()
	for range 2 { // a second sync changes nothing
		if _, err := deps.Services.Coins.SyncPlayVoided(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		u    *user
		id   uuid.UUID
		want api.CoinPurchaseStatus
	}{{&refunded, p1.Id, api.CoinPurchaseStatusRefunded}, {&chargedBack, p2.Id, api.CoinPurchaseStatusChargedBack}} {
		r := do(t, req{method: "GET", path: "/v1/coins/purchases/" + c.id.String(), as: c.u})
		expect(t, r, 200)
		var p api.CoinPurchase
		r.json(t, &p)
		if p.Status != c.want {
			t.Fatalf("status = %s, want %s", p.Status, c.want)
		}
		if w := wallet(t, c.u); w != 0 {
			t.Fatalf("wallet after reversal = %d", w)
		}
	}
}
