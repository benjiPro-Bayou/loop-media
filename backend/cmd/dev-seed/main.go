// Command dev-seed adds sample payouts and connectors to a development
// stack. It calls the payments and integrations services directly, as the
// existing finance and admin users, so every row goes through the same
// validation, double-entry ledger, outbox and audit log as an API call.
// It stands in for signing in with OTP, which a script cannot do. It is
// built only into the loop/dev-seed image (Compose profile "tools") and is
// never part of a deployment. Run it through infra/compose/seed.sh.
//
//	dev-seed -finance <id> -approver <id> -admin <id> -payee <id> [-payee <id> ...]
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/internal/integrations"
	"github.com/benjipro-bayou/loop-media/backend/internal/payments"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/db"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/secrets"
)

type ids []uuid.UUID

func (v *ids) String() string { return fmt.Sprint(*v) }
func (v *ids) Set(s string) error {
	id, err := uuid.Parse(s)
	if err != nil {
		return err
	}
	*v = append(*v, id)
	return nil
}

func main() {
	var finance, approver, admin string
	var payees ids
	flag.StringVar(&finance, "finance", "", "user id of the finance user who requests payouts")
	flag.StringVar(&approver, "approver", "", "user id of a second finance user who approves some of them")
	flag.StringVar(&admin, "admin", "", "user id of the admin who creates connectors")
	flag.Var(&payees, "payee", "user id of a payee (repeat)")
	flag.Parse()
	if os.Getenv("LOOP_ENV") != "development" {
		log.Fatal("dev-seed runs only with LOOP_ENV=development")
	}
	fin, appr, adm := mustID(finance), mustID(approver), mustID(admin)
	if len(payees) == 0 {
		log.Fatal("at least one -payee is required")
	}

	ctx := context.Background()
	dsn, err := secrets.ReadFile(os.Getenv("LOOP_DB_DSN_FILE"))
	if err != nil {
		log.Fatalf("read LOOP_DB_DSN_FILE: %v", err)
	}
	pool, err := db.Open(ctx, dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()

	// Interactive login with MFA just now: what the step-up policy needs.
	as := func(id uuid.UUID, name string, roles ...string) context.Context {
		return authz.WithPrincipal(ctx, authz.Principal{UserID: id, Username: name, Roles: roles, ACR: "mfa", AuthTime: time.Now()})
	}
	step := authz.StepUpPolicy{ACR: "mfa", MaxAge: 5 * time.Minute}
	pay := payments.New(pool, step)
	finCtx, apprCtx := as(fin, "finance", authz.RoleFinance), as(appr, "finance-approver", authz.RoleFinance)

	amounts := []int64{128460, 45250, 9900, 210000}
	for i, payee := range payees {
		amt := amounts[i%len(amounts)]
		po, err := pay.RequestPayout(finCtx, payments.PayoutRequest{
			PayeeID: payee, Amount: payments.Money{Currency: "USD", MinorUnits: amt},
			Reference: fmt.Sprintf("Weekly creator payout, week %d", 49-i%2),
		})
		if err != nil {
			log.Fatalf("request payout for %s: %v", payee, err)
		}
		state := "pending approval"
		if i%2 == 1 { // approve every second one so both states are visible
			if _, err := pay.ApprovePayout(apprCtx, po.ID); err != nil {
				log.Fatalf("approve payout %s: %v", po.ID, err)
			}
			state = "approved"
		}
		fmt.Printf("payout %s: %d.%02d USD to %s, %s\n", po.ID, amt/100, amt%100, payee, state)
	}

	hub := integrations.New(pool)
	admCtx := as(adm, "admin", authz.RoleAdmin, authz.RoleStaff)
	for _, c := range []struct {
		name, kind, url string
		settings        map[string]any
		refs            map[string]string
	}{
		{"Sandbox bank (USD payouts)", "bank", "https://bank.sandbox.example/v2", map[string]any{"timeout_seconds": 20, "currency": "USD"},
			map[string]string{"api_key": "vault:connectors/sandbox-bank#api_key"}},
		{"Sandbox SMS (one-time codes)", "sms", "https://sms.sandbox.example/v1", map[string]any{"sender_id": "LOOP", "region": "EU"},
			map[string]string{"token": "vault:connectors/sandbox-sms#token"}},
		{"Sandbox mobile money", "mobile_money", "https://momo.sandbox.example/api", map[string]any{"country": "KE"},
			map[string]string{"consumer_key": "vault:connectors/sandbox-momo#consumer_key"}},
	} {
		con, err := hub.Create(admCtx, c.name, c.kind)
		var p *httpx.Problem
		if errors.As(err, &p) && p.Status == 409 {
			fmt.Printf("connector %q already exists\n", c.name)
			continue
		}
		if err != nil {
			log.Fatalf("create connector %q: %v", c.name, err)
		}
		if _, err := hub.CreateVersion(admCtx, con.ID, integrations.VersionInput{BaseURL: c.url, Settings: c.settings, SecretRefs: c.refs}); err != nil {
			log.Fatalf("create connector version for %q: %v", c.name, err)
		}
		fmt.Printf("connector %s: %s (%s), version 1 saved\n", con.ID, c.name, c.kind)
	}
}

func mustID(s string) uuid.UUID {
	id, err := uuid.Parse(s)
	if err != nil {
		log.Fatalf("not a user id: %q", s)
	}
	return id
}
