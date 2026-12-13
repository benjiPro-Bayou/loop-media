package integration

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/admin"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/search"
)

// System health on the admin Overview (ADR 0043).

func mustHealth(h admin.HealthChecker, err error) admin.HealthChecker {
	if err != nil {
		panic(err)
	}
	return h
}

func healthProbes(sc *search.Client) []admin.Probe {
	return []admin.Probe{
		admin.DatabaseProbe(pool), admin.OutboxProbe(pool), admin.DeadLetterProbe(pool),
		{Name: "search", Check: func(ctx context.Context) (string, bool, error) {
			st, err := sc.Health(ctx)
			return "cluster " + st, st == "red", err
		}},
		{Name: "flaky", Check: func(context.Context) (string, bool, error) { return "", false, fmt.Errorf("connection refused") }},
	}
}

// fakeProm answers the two Prometheus API calls the checker makes.
func fakeProm() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/alerts", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"success","data":{"alerts":[
			{"labels":{"alertname":"OutboxBacklog","severity":"ticket"},"annotations":{"summary":"events wait","runbook":"docs/runbooks/outbox.md"},"state":"pending","activeAt":"2026-12-13T08:00:00Z"},
			{"labels":{"alertname":"CoreAPIHighLatency","severity":"page"},"annotations":{"summary":"p95 above 500 ms"},"state":"firing","activeAt":"2026-12-13T08:30:00Z"},
			{"labels":{"alertname":"Old"},"annotations":{},"state":"inactive","activeAt":"2026-12-13T07:00:00Z"}]}}`))
	})
	mux.HandleFunc("/api/v1/targets", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"success","data":{"activeTargets":[
			{"labels":{"job":"core-api"},"health":"up","lastError":"","lastScrapeDuration":0.004},
			{"labels":{"job":"media-worker"},"health":"down","lastError":"dial tcp: connection refused","lastScrapeDuration":0}]}}`))
	})
	return mux
}

func TestSystemHealth(t *testing.T) {
	user := signedUp(t)
	expect(t, do(t, req{method: "GET", path: "/v1/admin/health", as: &user}), 403)
	mod := signedUp(t, withRoles(authz.RoleModerator))
	h := call[api.SystemHealth](t, req{method: "GET", path: "/v1/admin/health", as: &mod}, 200)
	if !h.Monitoring || len(h.Incidents) != 2 || h.Incidents[0].Name != "CoreAPIHighLatency" || h.Incidents[1].Runbook != "docs/runbooks/outbox.md" {
		t.Fatalf("incidents = %+v", h.Incidents)
	}
	status := map[string]api.HealthComponentStatus{}
	for _, c := range h.Components {
		status[c.Name] = c.Status
	}
	if status["database"] != "up" || status["search"] != "up" || status["flaky"] != "down" ||
		status["metrics: core-api"] != "up" || status["metrics: media-worker"] != "down" || status["event relay"] == "" || status["dead letters"] == "" {
		t.Fatalf("components = %+v", h.Components)
	}
}
