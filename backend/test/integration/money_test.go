package integration

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
)

// creditPayee records money owed to a payee (as coin gifts will) with a
// balanced journal entry: debit revenue, credit payee liability.
func creditPayee(t *testing.T, payee uuid.UUID, currency string, amount int64) {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	acct := func(code string, owner *uuid.UUID) uuid.UUID {
		var id uuid.UUID
		err := tx.QueryRow(ctx, `INSERT INTO payments.accounts (id, code, owner_id, currency) VALUES ($1,$2,$3,$4)
			ON CONFLICT (code, owner_id, currency) DO UPDATE SET code = EXCLUDED.code RETURNING id`,
			uuid.New(), code, owner, currency).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	liab := acct("payee_liability", &payee)
	rev := acct("gift_revenue", nil)
	je := uuid.New()
	mustExec(t, tx, `INSERT INTO payments.journal_entries (id, kind, reference, created_by) VALUES ($1,'test_credit',$1,$1)`, je)
	mustExec(t, tx, `INSERT INTO payments.postings (id, journal_entry_id, account_id, amount_minor, currency) VALUES ($1,$2,$3,$4,$5)`, uuid.New(), je, rev, amount, currency)
	mustExec(t, tx, `INSERT INTO payments.postings (id, journal_entry_id, account_id, amount_minor, currency) VALUES ($1,$2,$3,$4,$5)`, uuid.New(), je, liab, -amount, currency)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}

func mustExec(t *testing.T, tx pgx.Tx, sql string, args ...any) {
	t.Helper()
	if _, err := tx.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func payoutBody(payee uuid.UUID, amount int64) map[string]any {
	return map[string]any{"payee_id": payee, "amount": map[string]any{"currency": "USD", "minor_units": amount}, "reference": "weekly"}
}

func TestPayoutMakerChecker(t *testing.T) {
	payee := uuid.New()
	creditPayee(t, payee, "USD", 10_000)

	plain := newUser(t)
	financeNoMFA := newUser(t, withRoles("finance"))
	maker := newUser(t, withRoles("finance"), withMFA(time.Minute))
	checker := newUser(t, withRoles("finance"), withMFA(time.Minute))
	staleMFA := newUser(t, withRoles("finance"), withMFA(time.Hour))

	expect(t, do(t, req{method: "POST", path: "/v1/payouts", as: &plain, idem: uuid.NewString(), body: payoutBody(payee, 100)}), 403)
	expect(t, do(t, req{method: "POST", path: "/v1/payouts", as: &financeNoMFA, idem: uuid.NewString(), body: payoutBody(payee, 100)}), 403)
	expect(t, do(t, req{method: "POST", path: "/v1/payouts", as: &staleMFA, idem: uuid.NewString(), body: payoutBody(payee, 100)}), 403)
	expect(t, do(t, req{method: "POST", path: "/v1/payouts", as: &maker, body: payoutBody(payee, 100)}), 400) // no Idempotency-Key
	expect(t, do(t, req{method: "POST", path: "/v1/payouts", as: &maker, idem: uuid.NewString(), body: payoutBody(payee, 20_000)}), 422)

	key := uuid.NewString()
	r := do(t, req{method: "POST", path: "/v1/payouts", as: &maker, idem: key, body: payoutBody(payee, 6_000)})
	expect(t, r, 201)
	var po api.Payout
	r.json(t, &po)
	if po.Status != api.PayoutStatusPendingApproval || po.RequestedBy != maker.ID {
		t.Fatalf("payout = %+v", po)
	}
	// Retrying with the same key does not move money twice.
	expect(t, do(t, req{method: "POST", path: "/v1/payouts", as: &maker, idem: key, body: payoutBody(payee, 6_000)}), 201)
	// The remaining 4,000 cannot cover another 6,000.
	expect(t, do(t, req{method: "POST", path: "/v1/payouts", as: &maker, idem: uuid.NewString(), body: payoutBody(payee, 6_000)}), 422)

	approve := "/v1/payouts/" + po.Id.String() + "/approve"
	expect(t, do(t, req{method: "POST", path: approve, as: &maker, idem: uuid.NewString()}), 403) // maker cannot check
	r = do(t, req{method: "POST", path: approve, as: &checker, idem: uuid.NewString()})
	expect(t, r, 200)
	r.json(t, &po)
	if po.Status != api.PayoutStatusApproved || po.ApprovedBy == nil || *po.ApprovedBy != checker.ID {
		t.Fatalf("approved payout = %+v", po)
	}
	expect(t, do(t, req{method: "POST", path: approve, as: &checker, idem: uuid.NewString()}), 409)
	if n := outboxCount(t, "payout.approved", "payout_id", po.Id.String()); n != 1 {
		t.Fatalf("payout.approved events = %d", n)
	}

	assertLedgerBalanced(t)
	var owed int64
	if err := pool.QueryRow(context.Background(), `SELECT -sum(p.amount_minor) FROM payments.postings p
		JOIN payments.accounts a ON a.id = p.account_id WHERE a.code = 'payee_liability' AND a.owner_id = $1`, payee).Scan(&owed); err != nil {
		t.Fatal(err)
	}
	if owed != 4_000 {
		t.Fatalf("payee still owed %d, want 4000", owed)
	}
}

func assertLedgerBalanced(t *testing.T) {
	t.Helper()
	var unbalanced int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM (SELECT journal_entry_id FROM payments.postings
		GROUP BY journal_entry_id, currency HAVING sum(amount_minor) <> 0) x`).Scan(&unbalanced); err != nil {
		t.Fatal(err)
	}
	if unbalanced != 0 {
		t.Fatalf("%d unbalanced journal entries", unbalanced)
	}
}

func TestLedgerRejectsUnbalancedAndChangedRows(t *testing.T) {
	ctx := context.Background()
	payee := uuid.New()
	creditPayee(t, payee, "EUR", 500)

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var acct uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM payments.accounts WHERE owner_id = $1`, payee).Scan(&acct); err != nil {
		t.Fatal(err)
	}
	je := uuid.New()
	mustExec(t, tx, `INSERT INTO payments.journal_entries (id, kind, reference, created_by) VALUES ($1,'bad',$1,$1)`, je)
	mustExec(t, tx, `INSERT INTO payments.postings (id, journal_entry_id, account_id, amount_minor, currency) VALUES ($1,$2,$3,100,'EUR')`, uuid.New(), je, acct)
	if err := tx.Commit(ctx); err == nil {
		t.Fatal("unbalanced journal entry committed")
	}

	if _, err := pool.Exec(ctx, `UPDATE payments.postings SET amount_minor = 1 WHERE account_id = $1`, acct); err == nil {
		t.Fatal("posting update allowed")
	}
	if _, err := pool.Exec(ctx, `DELETE FROM payments.postings WHERE account_id = $1`, acct); err == nil {
		t.Fatal("posting delete allowed")
	}
}
