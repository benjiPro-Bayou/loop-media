package integration

import (
	"context"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// TestContractSchemathesis runs Schemathesis against core-api with every
// check enabled: generated valid and invalid requests for each operation
// in the contract, and every response checked against it (status codes,
// content types, headers, schemas, and 5xx).
//
// It runs only when LOOP_SCHEMATHESIS names the command, for example
// LOOP_SCHEMATHESIS="uvx schemathesis==4.35.2" (make test-contract).
func TestContractSchemathesis(t *testing.T) {
	cmdline := os.Getenv("LOOP_SCHEMATHESIS")
	if cmdline == "" {
		t.Skip("set LOOP_SCHEMATHESIS to run the contract tests")
	}

	// Same wiring as the main test server, with a rate limit Schemathesis
	// will not hit; 429 behaviour is covered by security_test.go.
	d := deps
	d.RateLimiter = &httpx.RedisRateLimiter{Client: limiterClient, Limit: 1_000_000, Window: time.Minute, Prefix: "rl:contract:"}
	h, err := api.NewRouter(d)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()

	// One caller that may use every operation, with a fresh MFA login so
	// payout operations get past step-up.
	u := newUser(t, withRoles(authz.RoleAdmin, authz.RoleFinance, authz.RoleStaff), withMFA(0))

	spec, err := filepath.Abs("../../api/openapi/core-api.v1.yaml")
	if err != nil {
		t.Fatal(err)
	}
	config, err := filepath.Abs("../contract/schemathesis.toml")
	if err != nil {
		t.Fatal(err)
	}
	reports := os.Getenv("LOOP_CONTRACT_REPORTS")
	if reports == "" {
		reports = t.TempDir()
	}

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	fields := strings.Fields(cmdline)
	args := append(fields[1:],
		"--no-color", "--config-file", config, "run", spec,
		"--url", srv.URL+api.BasePath,
		"--header", "Authorization: Bearer "+u.token,
		// Every check runs by default. "--checks all" would also override
		// the exceptions in the config file.
		"--phases", "examples,coverage,fuzzing,stateful",
		"--max-examples", envOr("LOOP_CONTRACT_EXAMPLES", "50"),
		"--seed", envOr("LOOP_CONTRACT_SEED", "20261208"),
		"--workers", "4",
		"--report", "junit",
		"--report-dir", reports,
	)
	cmd := exec.CommandContext(ctx, fields[0], args...)
	cmd.Env = append(os.Environ(), "NO_PROXY=127.0.0.1,localhost", "no_proxy=127.0.0.1,localhost")
	out, err := cmd.CombinedOutput()
	t.Logf("schemathesis output:\n%s", strings.ReplaceAll(string(out), u.token, "<token>"))
	if err != nil {
		t.Fatalf("schemathesis failed: %v (JUnit report in %s)", err, reports)
	}
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
