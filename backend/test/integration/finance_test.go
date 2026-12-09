package integration

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
)

// The finance portal's reads: payouts list, overview, payee balances and
// the journal. XTS (the ISO 4217 test code) keeps the totals to this test.
func TestFinanceReads(t *testing.T) {
	payee := uuid.New()
	creditPayee(t, payee, "XTS", 10_000)
	maker := newUser(t, withRoles("finance"), withMFA(time.Minute))
	checker := newUser(t, withRoles("finance"), withMFA(time.Minute))
	body := func(n int64) map[string]any {
		return map[string]any{"payee_id": payee, "amount": map[string]any{"currency": "XTS", "minor_units": n}, "reference": "weekly"}
	}
	var a, b api.Payout
	r := do(t, req{method: "POST", path: "/v1/payouts", as: &maker, idem: uuid.NewString(), body: body(3_000)})
	expect(t, r, 201)
	r.json(t, &a)
	r = do(t, req{method: "POST", path: "/v1/payouts", as: &maker, idem: uuid.NewString(), body: body(2_000)})
	expect(t, r, 201)
	r.json(t, &b)
	expect(t, do(t, req{method: "POST", path: "/v1/payouts/" + a.Id.String() + "/approve", as: &checker, idem: uuid.NewString()}), 200)

	// Payouts: newest first, filtered by payee and status, paged.
	r = do(t, req{method: "GET", path: "/v1/payouts?limit=1&payee_id=" + payee.String(), as: &checker})
	expect(t, r, 200)
	var pp api.PayoutPage
	r.json(t, &pp)
	if len(pp.Items) != 1 || pp.Items[0].Id != b.Id || pp.NextCursor == nil {
		t.Fatalf("first page = %+v", pp)
	}
	r = do(t, req{method: "GET", path: "/v1/payouts?limit=1&payee_id=" + payee.String() + "&cursor=" + *pp.NextCursor, as: &checker})
	r.json(t, &pp)
	if len(pp.Items) != 1 || pp.Items[0].Id != a.Id || pp.Items[0].ApprovedBy == nil {
		t.Fatalf("second page = %+v", pp)
	}
	r = do(t, req{method: "GET", path: "/v1/payouts?status=pending_approval&payee_id=" + payee.String(), as: &checker})
	r.json(t, &pp)
	if len(pp.Items) != 1 || pp.Items[0].Id != b.Id {
		t.Fatalf("pending = %+v", pp)
	}
	expect(t, do(t, req{method: "GET", path: "/v1/payouts?status=lost", as: &checker}), 400)

	// Overview: 5,000 still owed, 5,000 in transit, one of each status.
	r = do(t, req{method: "GET", path: "/v1/finance/overview", as: &checker})
	expect(t, r, 200)
	var ov api.FinanceOverview
	r.json(t, &ov)
	var xts *api.CurrencyOverview
	for i := range ov.Currencies {
		if ov.Currencies[i].Currency == "XTS" {
			xts = &ov.Currencies[i]
		}
	}
	if xts == nil || xts.OwedToPayees != 5_000 || xts.InTransit != 5_000 || xts.Payees != 1 ||
		xts.PendingApprovalCount != 1 || xts.PendingApprovalAmount != 2_000 || xts.Approved30dCount != 1 || xts.Approved30dAmount != 3_000 {
		t.Fatalf("XTS overview = %+v", xts)
	}

	// Payee balance.
	r = do(t, req{method: "GET", path: "/v1/finance/payees?payee_id=" + payee.String(), as: &checker})
	expect(t, r, 200)
	var pb api.PayeeBalancePage
	r.json(t, &pb)
	if len(pb.Items) != 1 || pb.Items[0].Available != 5_000 || pb.Items[0].PendingApproval != 2_000 || pb.Items[0].LastPayoutAt == nil {
		t.Fatalf("payee = %+v", pb)
	}

	// Journal: each payout's entry balances.
	r = do(t, req{method: "GET", path: "/v1/finance/journal?reference=" + a.Id.String(), as: &checker})
	expect(t, r, 200)
	var jp api.JournalEntryPage
	r.json(t, &jp)
	if len(jp.Items) != 1 || jp.Items[0].Kind != "payout_requested" || len(jp.Items[0].Postings) != 2 ||
		jp.Items[0].Postings[0].AmountMinor+jp.Items[0].Postings[1].AmountMinor != 0 {
		t.Fatalf("journal = %+v", jp)
	}

	// Not for other staff.
	mod := newUser(t, withRoles("moderator"), withMFA(time.Minute))
	expect(t, do(t, req{method: "GET", path: "/v1/finance/overview", as: &mod}), 403)
}
