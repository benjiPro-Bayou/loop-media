package integration

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/audit"
)

type auditRow struct {
	Action  string
	ActorID uuid.UUID
}

func auditFor(t *testing.T, subjectType string, subject uuid.UUID) []auditRow {
	t.Helper()
	rows, err := pool.Query(context.Background(),
		`SELECT action, actor_id FROM audit.events WHERE subject_type = $1 AND subject_id = $2 ORDER BY seq`, subjectType, subject)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []auditRow
	for rows.Next() {
		var r auditRow
		if err := rows.Scan(&r.Action, &r.ActorID); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func assertChainIntact(t *testing.T, q audit.Querier) audit.Report {
	t.Helper()
	rep, err := audit.Verify(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Intact {
		t.Fatalf("audit chain broken at seq %d: %s", rep.BrokenAt, rep.Reason)
	}
	return rep
}

// recordDirect appends n rows outside any HTTP flow, for chain tests.
func recordDirect(t *testing.T, n int) {
	t.Helper()
	ctx := context.Background()
	for i := 0; i < n; i++ {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := audit.Record(ctx, tx, audit.Entry{Action: "test.recorded", SubjectType: "test", SubjectID: uuid.New(),
			Details: map[string]any{"i": i, "note": "ünïcode ✓"}}); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAuditRecordsPrivilegedActions(t *testing.T) {
	payee := uuid.New()
	creditPayee(t, payee, "USD", 1_000)
	maker := newUser(t, withRoles("finance"), withMFA(time.Minute))
	checker := newUser(t, withRoles("finance"), withMFA(time.Minute))

	r := do(t, req{method: "POST", path: "/v1/payouts", as: &maker, idem: uuid.NewString(), body: payoutBody(payee, 400)})
	expect(t, r, 201)
	var po api.Payout
	r.json(t, &po)
	expect(t, do(t, req{method: "POST", path: "/v1/payouts/" + po.Id.String() + "/approve", as: &checker, idem: uuid.NewString()}), 200)

	got := auditFor(t, "payout", po.Id)
	want := []auditRow{{audit.ActionPayoutRequested, maker.ID}, {audit.ActionPayoutApproved, checker.ID}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("payout audit = %+v, want %+v", got, want)
	}

	admin := newUser(t, withRoles("admin"))
	r = do(t, req{method: "POST", path: "/v1/admin/connectors", as: &admin, idem: uuid.NewString(),
		body: map[string]any{"name": "Audit " + uuid.NewString()[:8], "kind": "bank"}})
	expect(t, r, 201)
	var c api.Connector
	r.json(t, &c)
	expect(t, do(t, req{method: "POST", path: "/v1/admin/connectors/" + c.Id.String() + "/versions", as: &admin, idem: uuid.NewString(),
		body: map[string]any{"base_url": "https://bank.example", "settings": map[string]any{}, "secret_refs": map[string]any{"k": "vault:kv/connectors/a#k"}}}), 201)
	got = auditFor(t, "connector", c.Id)
	want = []auditRow{{audit.ActionConnectorCreated, admin.ID}, {audit.ActionConnectorVersionCreated, admin.ID}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("connector audit = %+v, want %+v", got, want)
	}

	assertChainIntact(t, pool)
}

// An audit row exists only if the business write committed.
func TestAuditCommitsWithTheBusinessWrite(t *testing.T) {
	ctx := context.Background()
	payee := uuid.New()
	creditPayee(t, payee, "USD", 100)
	maker := newUser(t, withRoles("finance"), withMFA(time.Minute))
	expect(t, do(t, req{method: "POST", path: "/v1/payouts", as: &maker, idem: uuid.NewString(), body: payoutBody(payee, 500)}), 422)
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit.events WHERE details->>'payee_id' = $1`, payee.String()).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("rejected payout left %d audit rows", n)
	}

	subject := uuid.New()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := audit.Record(ctx, tx, audit.Entry{Action: "test.rolled_back", SubjectType: "test", SubjectID: subject}); err != nil {
		t.Fatal(err)
	}
	_ = tx.Rollback(ctx)
	if rows := auditFor(t, "test", subject); len(rows) != 0 {
		t.Fatalf("rolled-back audit row persisted: %+v", rows)
	}
	assertChainIntact(t, pool)
}

func TestAuditRowsAreAppendOnly(t *testing.T) {
	ctx := context.Background()
	recordDirect(t, 1)
	for _, sql := range []string{
		`UPDATE audit.events SET action = 'test.forged'`,
		`DELETE FROM audit.events`,
		`TRUNCATE audit.events`,
	} {
		if _, err := pool.Exec(ctx, sql); err == nil {
			t.Errorf("%q succeeded", sql)
		}
	}

	// A client cannot choose seq, time or hashes: the trigger overwrites them.
	id, subject := uuid.New(), uuid.New()
	zero := make([]byte, 32)
	if _, err := pool.Exec(ctx, `INSERT INTO audit.events (seq, id, occurred_at, action, subject_type, subject_id, prev_hash, hash)
		VALUES (1, $1, '2000-01-01Z', 'test.forged', 'test', $2, $3, $3)`, id, subject, zero); err != nil {
		t.Fatal(err)
	}
	var seq int64
	var hash []byte
	var at time.Time
	if err := pool.QueryRow(ctx, `SELECT seq, hash, occurred_at FROM audit.events WHERE id = $1`, id).Scan(&seq, &hash, &at); err != nil {
		t.Fatal(err)
	}
	if seq == 1 || string(hash) == string(zero) || at.Year() == 2000 {
		t.Fatalf("client-supplied chain fields kept: seq=%d at=%s", seq, at)
	}
	assertChainIntact(t, pool)
}

// Tampering by someone who can bypass the triggers (a database superuser)
// is detected. Done in a transaction that is rolled back.
func TestAuditVerifyDetectsTampering(t *testing.T) {
	ctx := context.Background()
	recordDirect(t, 3)
	before := assertChainIntact(t, pool)

	for name, tamper := range map[string]string{
		"changed details": `UPDATE audit.events SET details = '{"amount_minor": 1}' WHERE seq = $1`,
		"deleted row":     `DELETE FROM audit.events WHERE seq = $1`,
		"changed actor":   `UPDATE audit.events SET actor_id = gen_random_uuid() WHERE seq = $1`,
	} {
		t.Run(name, func(t *testing.T) {
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(ctx)
			mustExec(t, tx, `ALTER TABLE audit.events DISABLE TRIGGER events_append_only`)
			target := before.Rows - 1
			mustExec(t, tx, tamper, target)
			rep, err := audit.Verify(ctx, tx)
			if err != nil {
				t.Fatal(err)
			}
			if rep.Intact {
				t.Fatal("tampering not detected")
			}
			if rep.BrokenAt != target && rep.BrokenAt != target+1 {
				t.Fatalf("broken at %d, want %d or %d (%s)", rep.BrokenAt, target, target+1, rep.Reason)
			}
		})
	}
	assertChainIntact(t, pool)
}

// Concurrent writers still produce one gap-free chain.
func TestAuditChainUnderConcurrentWriters(t *testing.T) {
	before := assertChainIntact(t, pool)
	var wg sync.WaitGroup
	errs := make(chan error, 40)
	for w := 0; w < 8; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx := context.Background()
			for i := 0; i < 5; i++ {
				tx, err := pool.Begin(ctx)
				if err != nil {
					errs <- err
					return
				}
				err = audit.Record(ctx, tx, audit.Entry{Action: "test.concurrent", SubjectType: "test", SubjectID: uuid.New()})
				if err == nil {
					err = tx.Commit(ctx)
				} else {
					_ = tx.Rollback(ctx)
				}
				if err != nil {
					errs <- err
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	after := assertChainIntact(t, pool)
	if after.Rows != before.Rows+40 {
		t.Fatalf("rows %d -> %d, want +40", before.Rows, after.Rows)
	}
}
