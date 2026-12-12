package integration

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/coins"
	"github.com/benjipro-bayou/loop-media/backend/internal/live"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
)

// giftHold is the harness's earnings hold: gifts are due at once, and the
// test runs the release job itself.
const giftHold = 0

var (
	giftRose = uuid.MustParse("7c0a0003-0000-4000-8000-000000000001")
	giftStar = uuid.MustParse("7c0a0003-0000-4000-8000-000000000020")
)

// liveStream starts a LIVE stream for creator and returns its ID.
func liveStream(t *testing.T, creator *user) uuid.UUID {
	t.Helper()
	setup := liveCall[api.LiveStreamSetup](t, req{method: "POST", path: "/v1/live/streams", as: creator, idem: uuid.NewString(),
		body: map[string]any{"title": "Gifts welcome"}}, 201)
	admit := liveSvc(authz.StepUpPolicy{}, live.Deps{})
	if v, err := admit.Admit(context.Background(), live.Admission{Direction: "incoming", Status: "opening", URL: "rtmp://ome:1935/app/" + setup.StreamKey}); err != nil || !v.Allowed {
		t.Fatalf("not admitted: %+v %v", v, err)
	}
	return setup.Stream.Id
}

func sendGift(t *testing.T, as *user, stream, gift uuid.UUID, count int) response {
	t.Helper()
	return do(t, req{method: "POST", path: "/v1/live/streams/" + stream.String() + "/gifts", as: as, idem: uuid.NewString(),
		body: map[string]any{"gift_id": gift, "count": count}})
}

func earnings(t *testing.T, u *user) api.GiftEarnings {
	t.Helper()
	r := do(t, req{method: "GET", path: "/v1/coins/earnings", as: u})
	expect(t, r, 200)
	var e api.GiftEarnings
	r.json(t, &e)
	return e
}

func TestGiftCatalogue(t *testing.T) {
	u := newUser(t)
	r := do(t, req{method: "GET", path: "/v1/coins/gifts", as: &u})
	expect(t, r, 200)
	var list api.GiftList
	r.json(t, &list)
	if len(list.Items) < 4 || list.Items[0].Name != "Rose" || list.Items[0].Coins != 1 || list.Items[0].Icon != "local_florist" {
		t.Fatalf("gifts = %+v", list.Items)
	}
}

func TestLiveGiftsToCreatorEarnings(t *testing.T) {
	creator, viewer, broke := signedUp(t), signedUp(t), signedUp(t)
	stream := liveStream(t, &creator)
	buyCoins(t, &viewer, pack1400ETB) // 1,400 coins for 3,199 ETB

	// Refusals: no coins, own stream, bad count, unknown gift, unknown stream.
	expect(t, sendGift(t, &broke, stream, giftStar, 1), 422)
	expect(t, sendGift(t, &creator, stream, giftRose, 1), 422)
	expect(t, sendGift(t, &viewer, stream, giftStar, 0), 400)
	expect(t, sendGift(t, &viewer, stream, uuid.New(), 1), 400)
	expect(t, sendGift(t, &viewer, uuid.New(), giftStar, 1), 404)

	// 2 Stars (40 coins) and a Rose (1 coin).
	r := sendGift(t, &viewer, stream, giftStar, 2)
	expect(t, r, 201)
	var sent api.GiftSent
	r.json(t, &sent)
	if sent.Coins != 40 || sent.Balance != 1360 || sent.Count != 2 {
		t.Fatalf("sent = %+v", sent)
	}
	expect(t, sendGift(t, &viewer, stream, giftRose, 1), 201)
	if w := wallet(t, &viewer); w != 1359 {
		t.Fatalf("wallet = %d, want 1359", w)
	}
	// Too many: 99 Stars is 1,980 coins.
	expect(t, sendGift(t, &viewer, stream, giftStar, 99), 422)

	// Every viewer sees the gifts in the chat.
	chat := liveCall[api.LiveChatPage](t, req{method: "GET", path: "/v1/live/streams/" + stream.String() + "/chat", as: &creator}, 200)
	var gifts int
	for _, m := range chat.Items {
		if m.Gift != nil {
			gifts++
			if m.AuthorId != viewer.ID {
				t.Fatalf("gift line by %s", m.AuthorId)
			}
		}
	}
	if gifts != 2 {
		t.Fatalf("gift lines = %d in %+v", gifts, chat.Items)
	}

	// The creator: 41 diamonds = 20 US cents (0.5 cent each, floor), on hold.
	e := earnings(t, &creator)
	if e.Currency != "USD" || e.Gifts != 2 || e.Diamonds != 41 || e.OnHold != 20 || e.Released != 0 || e.Available != 0 {
		t.Fatalf("earnings before release = %+v", e)
	}
	rr := do(t, req{method: "GET", path: "/v1/coins/earnings/gifts", as: &creator})
	expect(t, rr, 200)
	var recv api.GiftSendPage
	rr.json(t, &recv)
	if len(recv.Items) != 2 || recv.Items[0].SenderId != viewer.ID {
		t.Fatalf("received = %+v", recv.Items)
	}

	// The hold ends: earnings become the payee balance finance can pay out.
	if _, err := coins.ReleaseEarnings(context.Background(), pool, time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	e = earnings(t, &creator)
	if e.OnHold != 0 || e.Released != 20 || e.Available != 20 {
		t.Fatalf("earnings after release = %+v", e)
	}
	// Running it again moves nothing.
	if _, err := coins.ReleaseEarnings(context.Background(), pool, time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if e2 := earnings(t, &creator); e2 != e {
		t.Fatalf("second release changed %+v to %+v", e, e2)
	}
	// One more Rose: 42 diamonds = 21 cents; no cent is lost to rounding.
	expect(t, sendGift(t, &viewer, stream, giftRose, 1), 201)
	if e = earnings(t, &creator); e.OnHold != 1 || e.Diamonds != 42 {
		t.Fatalf("earnings after a Rose = %+v", e)
	}

	// Finance pays it with the existing payouts.
	maker := newUser(t, withRoles("finance"), withMFA(time.Minute))
	expect(t, do(t, req{method: "POST", path: "/v1/payouts", as: &maker, idem: uuid.NewString(), body: payoutBody(creator.ID, 20)}), 201)

	// The ledger: revenue recognised in birr in proportion to coins spent
	// (42 of 1,400 coins of 319,900 santim = 9,597).
	var revenue int64
	if err := pool.QueryRow(t.Context(), `SELECT COALESCE(sum(p.amount_minor), 0) FROM payments.postings p
		JOIN payments.accounts a ON a.id = p.account_id JOIN payments.journal_entries j ON j.id = p.journal_entry_id
		JOIN coins.gift_sends g ON g.id = j.reference
		WHERE a.code = 'gift_revenue' AND a.currency = 'ETB' AND g.sender_id = $1`, viewer.ID).Scan(&revenue); err != nil {
		t.Fatal(err)
	}
	if revenue > -9590 || revenue < -9600 {
		t.Fatalf("ETB gift revenue = %d, want about -9597", revenue)
	}

	// Finance sees the gifts.
	fin := newUser(t, withRoles("finance"), withMFA(time.Minute))
	rr = do(t, req{method: "GET", path: "/v1/finance/coins", as: &fin})
	expect(t, rr, 200)
	var sum api.CoinsSummary
	rr.json(t, &sum)
	if sum.GiftsSent < 3 || sum.CoinsSpent < 42 || sum.CreatorShare < 21 {
		t.Fatalf("summary = %+v", sum)
	}
}

func TestHelpdeskSeesCustomerCoins(t *testing.T) {
	customer := newUser(t)
	buyCoins(t, &customer, pack1400USD)
	path := "/v1/helpdesk/requesters/" + customer.ID.String() + "/coins"
	plainAgent := newUser(t, withRoles(authz.RoleSupport))
	agent := newUser(t, withRoles(authz.RoleSupport), withMFA(time.Minute))
	expect(t, do(t, req{method: "GET", path: path, as: &customer}), 403)
	expect(t, do(t, req{method: "GET", path: path, as: &plainAgent}), 403)
	r := do(t, req{method: "GET", path: path, as: &agent})
	expect(t, r, 200)
	var c api.CustomerCoins
	r.json(t, &c)
	if c.Coins != 1400 || len(c.Transactions) != 1 || len(c.Purchases) != 1 || c.Purchases[0].Status != api.CoinPurchaseStatusCompleted {
		t.Fatalf("customer coins = %+v", c)
	}
	if n := auditCount(t, "coins.viewed_by_support", customer.ID); n != 1 {
		t.Fatalf("audit rows = %d", n)
	}
}
