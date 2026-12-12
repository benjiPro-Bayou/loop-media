package integration

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/coins"
	"github.com/benjipro-bayou/loop-media/backend/internal/payments"
)

var (
	giftRocket  = uuid.MustParse("7c0a0003-0000-4000-8000-000000000099")
	pack3500USD = uuid.MustParse("7c0a0001-0000-4000-8000-000000003500")
	pack5000USD = uuid.MustParse("7c0a0001-0000-4000-8000-000000005000")
)

func reversalEvent(typ string, p api.CoinPurchase) map[string]any {
	return map[string]any{"id": "evt_" + uuid.NewString(), "type": typ, "ref": "fake_" + p.Id.String(), "reason": "requested_by_customer",
		"amount": map[string]any{"currency": p.Price.Currency, "minor_units": p.Price.MinorUnits}}
}

func purchaseStatus(t *testing.T, u *user, id uuid.UUID) api.CoinPurchaseStatus {
	t.Helper()
	r := do(t, req{method: "GET", path: "/v1/coins/purchases/" + id.String(), as: u})
	expect(t, r, 200)
	var p api.CoinPurchase
	r.json(t, &p)
	return p.Status
}

func balance(t *testing.T, code string, owner uuid.UUID, currency string) int64 {
	t.Helper()
	b, err := payments.BalanceOf(context.Background(), pool, code, owner, currency)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// historyLine finds a wallet history line of kind; lines written in one
// transaction share a timestamp, so their order is not fixed.
func historyLine(t *testing.T, u *user, kind api.CoinTransactionKind) (int64, bool) {
	t.Helper()
	r := do(t, req{method: "GET", path: "/v1/coins/wallet/transactions", as: u})
	expect(t, r, 200)
	var page api.CoinTransactionPage
	r.json(t, &page)
	for _, it := range page.Items {
		if it.Kind == kind {
			return it.Coins, true
		}
	}
	return 0, false
}

// A refund after the buyer spent coins on gifts still on hold: the gifts
// are clawed back from the creator and nothing is owed.
func TestRefundClawsBackGiftsOnHold(t *testing.T) {
	creator, viewer := signedUp(t), signedUp(t)
	stream := liveStream(t, &creator)
	p := buyCoins(t, &viewer, pack1400ETB) // 1,400 coins for 3,199 ETB
	expect(t, sendGift(t, &viewer, stream, giftRocket, 10), 201)
	if w := wallet(t, &viewer); w != 410 {
		t.Fatalf("wallet = %d, want 410", w)
	}
	if e := earnings(t, &creator); e.Diamonds != 990 || e.OnHold != 495 {
		t.Fatalf("earnings = %+v", e)
	}

	// A refund for a purchase never paid changes nothing; nor does a replay.
	pending := startPurchase(t, &viewer, pack1400ETB)
	expect(t, payWebhookStatus(t, reversalEvent(coins.EventChargeRefunded, pending)), 204)
	if st := purchaseStatus(t, &viewer, pending.Id); st != api.CoinPurchaseStatusPending {
		t.Fatalf("pending purchase is %s", st)
	}

	ev := reversalEvent(coins.EventChargeRefunded, p)
	expect(t, payWebhookStatus(t, ev), 204)
	expect(t, payWebhookStatus(t, ev), 204) // replay
	if st := purchaseStatus(t, &viewer, p.Id); st != api.CoinPurchaseStatusRefunded {
		t.Fatalf("status = %s", st)
	}
	if w := wallet(t, &viewer); w != 0 {
		t.Fatalf("wallet after refund = %d, want 0", w)
	}
	if c, ok := historyLine(t, &viewer, api.CoinTransactionKindRefund); !ok || c != -1400 {
		t.Fatalf("refund line = %d %v", c, ok)
	}
	if c, ok := historyLine(t, &viewer, api.CoinTransactionKindGiftReversed); !ok || c != 990 {
		t.Fatalf("gift reversed line = %d %v", c, ok)
	}
	if e := earnings(t, &creator); e.Diamonds != 0 || e.OnHold != 0 {
		t.Fatalf("earnings after clawback = %+v", e)
	}
	// Ledger: no liability left, and the creator's hold is empty.
	if b := balance(t, payments.AccountCoinLiability, viewer.ID, "ETB"); b != 0 {
		t.Fatalf("liability = %d", b)
	}
	if b := balance(t, payments.AccountEarningsHold, creator.ID, "USD"); b != 0 {
		t.Fatalf("creator hold = %d", b)
	}
}

// A chargeback after the creator was paid: the creator keeps the money,
// the buyer's wallet goes negative, and the next purchase pays it off.
func TestChargebackLeavesNegativeWallet(t *testing.T) {
	creator, viewer := signedUp(t), signedUp(t)
	stream := liveStream(t, &creator)
	p := buyCoins(t, &viewer, pack1400USD) // 19.99 USD
	expect(t, sendGift(t, &viewer, stream, giftRocket, 10), 201)
	if _, err := coins.ReleaseEarnings(context.Background(), pool, time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}

	expect(t, payWebhookStatus(t, reversalEvent(coins.EventChargeDisputed, p)), 204)
	if st := purchaseStatus(t, &viewer, p.Id); st != api.CoinPurchaseStatusChargedBack {
		t.Fatalf("status = %s", st)
	}
	if w := wallet(t, &viewer); w != -990 {
		t.Fatalf("wallet = %d, want -990", w)
	}
	if c, ok := historyLine(t, &viewer, api.CoinTransactionKindChargeback); !ok || c != -1400 {
		t.Fatalf("chargeback line = %d %v", c, ok)
	}
	if e := earnings(t, &creator); e.Diamonds != 990 || e.Available != 495 {
		t.Fatalf("creator earnings = %+v", e)
	}
	r := sendGift(t, &viewer, stream, giftRose, 1)
	expect(t, r, 422)
	if pr := r.problem(t); !bytes.HasSuffix([]byte(pr.Type), []byte("insufficient-coins")) {
		t.Fatalf("problem = %+v", pr)
	}

	// Buying again pays off the 990 coins owed; their share of the price is
	// revenue at once, only the rest is held for the 410 coins left.
	buyCoins(t, &viewer, pack1400USD)
	if w := wallet(t, &viewer); w != 410 {
		t.Fatalf("wallet = %d, want 410", w)
	}
	// 19.99 x 990 / 1,400 = 14.13 is revenue; 5.86 stays unspent.
	if b := balance(t, payments.AccountCoinLiability, viewer.ID, "USD"); b != -586 {
		t.Fatalf("liability = %d, want -586", b)
	}
}

func TestNewAccountDailyCoinLimit(t *testing.T) {
	buyer := signedUp(t)
	startPurchase(t, &buyer, pack5000USD) // pending purchases count
	r := do(t, req{method: "POST", path: "/v1/coins/purchases", as: &buyer, idem: uuid.NewString(), body: map[string]any{"pack_id": pack3500USD}})
	expect(t, r, 422)
	if pr := r.problem(t); !bytes.HasSuffix([]byte(pr.Type), []byte("coins-daily-limit")) {
		t.Fatalf("problem = %+v", pr)
	}
	startPurchase(t, &buyer, pack1400USD) // 6,400 coins today: under 7,000
}

func payWebhookStatus(t *testing.T, event map[string]any) response {
	t.Helper()
	return response{Status: payWebhook(t, event, time.Now(), fakePay.Secret)}
}
