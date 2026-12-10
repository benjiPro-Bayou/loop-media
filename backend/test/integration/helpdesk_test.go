package integration

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/helpdesk"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

func openTicket(t *testing.T, u *user, body map[string]any) api.SupportTicketDetail {
	t.Helper()
	r := do(t, req{method: "POST", path: "/v1/support/tickets", as: u, idem: uuid.NewString(), body: body})
	expect(t, r, 201)
	var out api.SupportTicketDetail
	r.json(t, &out)
	return out
}

func TestSupportTicketLifecycle(t *testing.T) {
	customer, other := signedUp(t), signedUp(t)
	agent := signedUp(t, withRoles(authz.RoleSupport), withMFA(time.Minute))
	tk := openTicket(t, &customer, map[string]any{"subject": "  Payout missing ", "category": "payments", "channel": "app",
		"body": "I requested a payout on Monday."})
	if tk.Status != "new" || tk.Subject != "Payout missing" || tk.Number < 10001 || len(tk.Messages) != 1 || tk.Messages[0].FromAgent {
		t.Fatalf("opened = %+v", tk)
	}
	path := "/v1/support/tickets/" + tk.Id.String()

	// Only the requester sees the ticket; customers cannot use the desk.
	expect(t, do(t, req{method: "GET", path: path, as: &other}), 404)
	expect(t, do(t, req{method: "POST", path: path + "/messages", as: &other, idem: uuid.NewString(), body: map[string]any{"body": "hi"}}), 404)
	expect(t, do(t, req{method: "GET", path: "/v1/helpdesk/tickets?view=unassigned", as: &customer}), 403)

	// The agent finds it unassigned, due within a day (normal priority).
	r := do(t, req{method: "GET", path: "/v1/helpdesk/tickets?view=unassigned&limit=100", as: &agent})
	expect(t, r, 200)
	var q api.HelpdeskTicketPage
	r.json(t, &q)
	var found *api.HelpdeskTicket
	for i := range q.Items {
		if q.Items[i].Id == tk.Id {
			found = &q.Items[i]
		}
	}
	if found == nil || found.Priority != "normal" || found.RequesterId != customer.ID ||
		found.SlaDueAt.Sub(found.CreatedAt).Round(time.Minute) != 24*time.Hour {
		t.Fatalf("queue item = %+v", found)
	}

	// Escalating moves the due time; taking it puts it in "mine".
	desk := "/v1/helpdesk/tickets/" + tk.Id.String()
	r = do(t, req{method: "PATCH", path: desk, as: &agent, body: map[string]any{"priority": "urgent", "assign": "me"}})
	expect(t, r, 200)
	var d api.HelpdeskTicketDetail
	r.json(t, &d)
	if d.Priority != "urgent" || d.AssigneeId == nil || *d.AssigneeId != agent.ID || d.SlaDueAt.Sub(d.CreatedAt).Round(time.Minute) != time.Hour {
		t.Fatalf("after escalate = %+v", d)
	}
	r = do(t, req{method: "GET", path: "/v1/helpdesk/stats", as: &agent})
	expect(t, r, 200)
	var st api.HelpdeskStats
	r.json(t, &st)
	if st.Mine < 1 {
		t.Fatalf("stats = %+v", st)
	}

	// An internal note stays internal; a public reply waits on the customer.
	expect(t, do(t, req{method: "POST", path: desk + "/replies", as: &agent, idem: uuid.NewString(),
		body: map[string]any{"body": "Checked the payout queue.", "internal": true}}), 200)
	r = do(t, req{method: "POST", path: desk + "/replies", as: &agent, idem: uuid.NewString(),
		body: map[string]any{"body": "It is with finance for approval."}})
	expect(t, r, 200)
	r.json(t, &d)
	if d.Status != "pending" || d.FirstResponseAt == nil || len(d.Messages) != 3 || !d.Messages[1].Internal {
		t.Fatalf("after replies = %+v", d)
	}
	r = do(t, req{method: "GET", path: path, as: &customer})
	expect(t, r, 200)
	r.json(t, &tk)
	if tk.Status != "pending" || len(tk.Messages) != 2 || !tk.Messages[1].FromAgent || tk.Messages[1].Body != "It is with finance for approval." {
		t.Fatalf("customer view = %+v", tk)
	}

	// The customer is notified, and their answer reopens the ticket.
	eventually(t, "support_reply notification", func() bool {
		for _, n := range notificationsOf(t, &customer).Items {
			if n.Kind == "support_reply" && n.TicketId != nil && *n.TicketId == tk.Id && n.Status == "pending" {
				return true
			}
		}
		return false
	})
	r = do(t, req{method: "POST", path: path + "/messages", as: &customer, idem: uuid.NewString(), body: map[string]any{"body": "Thanks!"}})
	expect(t, r, 200)
	r.json(t, &tk)
	if tk.Status != "open" || len(tk.Messages) != 3 {
		t.Fatalf("after follow-up = %+v", tk)
	}

	// Solving records the time; the change is on the audit trail.
	r = do(t, req{method: "POST", path: desk + "/replies", as: &agent, idem: uuid.NewString(),
		body: map[string]any{"body": "Glad to help.", "status": "solved"}})
	r.json(t, &d)
	if d.Status != "solved" || d.SolvedAt == nil {
		t.Fatalf("solved = %+v", d)
	}
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM audit.events WHERE action = 'ticket.updated' AND subject_id = $1`, tk.Id).Scan(&n); err != nil || n != 1 {
		t.Fatalf("audit rows = %d, %v", n, err)
	}

	// The customer panel lists their tickets; macros are there.
	r = do(t, req{method: "GET", path: "/v1/helpdesk/requesters/" + customer.ID.String() + "/tickets", as: &agent})
	expect(t, r, 200)
	r.json(t, &q)
	if len(q.Items) != 1 || q.Items[0].Id != tk.Id {
		t.Fatalf("requester tickets = %+v", q)
	}
	r = do(t, req{method: "GET", path: "/v1/helpdesk/macros", as: &agent})
	expect(t, r, 200)
	var ms api.HelpdeskMacroList
	r.json(t, &ms)
	if len(ms.Items) < 4 {
		t.Fatalf("macros = %+v", ms)
	}
}

func TestSupportTicketLimitsAndValidation(t *testing.T) {
	customer := signedUp(t)
	agent := signedUp(t, withRoles(authz.RoleSupport), withMFA(time.Minute))
	stale := signedUp(t, withRoles(authz.RoleSupport))
	expect(t, do(t, req{method: "POST", path: "/v1/support/tickets", as: &customer, idem: uuid.NewString(),
		body: map[string]any{"subject": "x", "category": "billing", "channel": "app", "body": "y"}}), 400)
	tk := openTicket(t, &customer, map[string]any{"subject": "Someone threatens me", "category": "safety", "channel": "web", "body": "Help"})
	desk := "/v1/helpdesk/tickets/" + tk.Id.String()
	r := do(t, req{method: "GET", path: desk, as: &agent})
	expect(t, r, 200)
	var d api.HelpdeskTicketDetail
	r.json(t, &d)
	if d.Priority != "high" {
		t.Fatalf("safety priority = %s", d.Priority)
	}
	// Step-up MFA is required for the desk.
	expect(t, do(t, req{method: "GET", path: desk, as: &stale}), 403)
	expect(t, do(t, req{method: "GET", path: "/v1/helpdesk/tickets/" + uuid.NewString(), as: &agent}), 404)
	for i := 1; i < helpdesk.MaxUnsolved; i++ {
		openTicket(t, &customer, map[string]any{"subject": "More", "category": "other", "channel": "app", "body": "Again"})
	}
	r = do(t, req{method: "POST", path: "/v1/support/tickets", as: &customer, idem: uuid.NewString(),
		body: map[string]any{"subject": "One too many", "category": "other", "channel": "app", "body": "Again"}})
	expect(t, r, 422)

	// The service refuses agent calls without the role, HTTP or not.
	svc := helpdesk.New(pool, authz.StepUpPolicy{ACR: "mfa", MaxAge: 5 * time.Minute})
	ctx := authz.WithPrincipal(context.Background(), authz.Principal{UserID: customer.ID})
	var p *httpx.Problem
	if _, err := svc.Inspect(ctx, tk.Id); !errors.As(err, &p) || p.Status != 403 {
		t.Fatalf("Inspect without role: %v", err)
	}
}
