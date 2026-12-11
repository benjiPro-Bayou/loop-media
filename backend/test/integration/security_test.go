package integration

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/integrations"
	"github.com/benjipro-bayou/loop-media/backend/internal/payments"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// operation is one method and path from the embedded OpenAPI contract,
// with path parameters filled in.
type operation struct {
	method, path, id string
	roles            []string // realm roles any of which the operation needs
}

// staffOnly lists operations that need a role, by operationId. Every other
// operation needs only a signed-in user.
var staffOnly = map[string][]string{
	"requestPayout":          {authz.RoleFinance},
	"approvePayout":          {authz.RoleFinance},
	"listConnectors":         {authz.RoleAdmin},
	"createConnector":        {authz.RoleAdmin},
	"createConnectorVersion": {authz.RoleAdmin},
	"listReportQueue":        {authz.RoleModerator},
	"decideReport":           {authz.RoleModerator},
	"getModerationReport":    {authz.RoleModerator},
	"listTargetReports":      {authz.RoleModerator},
	"getModerationStats":     {authz.RoleModerator},
	"listAuditEvents":        {authz.RoleAdmin},
	"listPayouts":            {authz.RoleFinance},
	"getFinanceOverview":     {authz.RoleFinance},
	"listPayeeBalances":      {authz.RoleFinance},
	"listJournalEntries":     {authz.RoleFinance},
	"listHelpdeskQueue":      {authz.RoleSupport},
	"getHelpdeskStats":       {authz.RoleSupport},
	"listHelpdeskMacros":     {authz.RoleSupport},
	"listRequesterTickets":   {authz.RoleSupport},
	"getHelpdeskTicket":      {authz.RoleSupport},
	"updateHelpdeskTicket":   {authz.RoleSupport},
	"replyHelpdeskTicket":    {authz.RoleSupport},
	"listAdvertisers":        {authz.RoleAds},
	"createAdvertiser":       {authz.RoleAds},
	"getAdvertiser":          {authz.RoleAds},
	"decideAdvertiserKyb":    {authz.RoleAds},
	"listCampaigns":          {authz.RoleAds},
	"createCampaign":         {authz.RoleAds},
	"getCampaign":            {authz.RoleAds},
	"reviewCampaign":         {authz.RoleAds},
	"getAdsStats":            {authz.RoleAds},
	"stopLiveStream":         {authz.RoleModerator},
	"getLiveMonitor":         {authz.RoleModerator},
	"listAdminUsers":         {authz.RoleModerator},
	"getStandingCounts":      {authz.RoleModerator},
	"getAdminUser":           {authz.RoleModerator},
	"actOnAccount":           {authz.RoleModerator},
	"listAdminVideos":        {authz.RoleModerator},
	"removeVideo":            {authz.RoleModerator},
	"restoreVideo":           {authz.RoleModerator},
	"listAppeals":            {authz.RoleModerator},
	"getAppealStats":         {authz.RoleModerator},
	"getAppeal":              {authz.RoleModerator},
	"decideAppeal":           {authz.RoleModerator},
	"listRules":              {authz.RoleModerator},
	"createRule":             {authz.RoleModerator},
	"updateRule":             {authz.RoleModerator},
	"testRules":              {authz.RoleModerator},
	"listKeywordLists":       {authz.RoleModerator},
	"createKeywordList":      {authz.RoleModerator},
	"updateKeywordList":      {authz.RoleModerator},
	"listBlockedDomains":     {authz.RoleModerator},
	"blockDomain":            {authz.RoleModerator},
	"unblockDomain":          {authz.RoleModerator},
	"searchLogs":             {authz.RoleAdmin},
	"listLogServices":        {authz.RoleAdmin},
	"listDeadLetters":        {authz.RoleAdmin},
	"replayDeadLetter":       {authz.RoleAdmin},
	"dismissDeadLetter":      {authz.RoleAdmin},
}

var pathParam = regexp.MustCompile(`\{[a-z_]+\}`)

// allOperations reads the contract, so a new endpoint is covered by these
// tests without anyone adding it here.
func allOperations(t *testing.T) []operation {
	t.Helper()
	spec, err := api.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	var ops []operation
	for path, item := range spec.Paths.Map() {
		for method, op := range item.Operations() {
			if (op.Security != nil && len(*op.Security) == 0) || (op.Security == nil && len(spec.Security) == 0) {
				t.Fatalf("%s %s is not protected by a security requirement in the contract", method, path)
			}
			// oapi-codegen capitalises IDs in the embedded copy.
			id := strings.ToLower(op.OperationID[:1]) + op.OperationID[1:]
			ops = append(ops, operation{
				method: method, id: id, roles: staffOnly[id],
				path: api.BasePath + pathParam.ReplaceAllString(path, uuid.NewString()),
			})
		}
	}
	sort.Slice(ops, func(i, j int) bool { return ops[i].id < ops[j].id })
	if len(ops) < 12 {
		t.Fatalf("only %d operations found", len(ops))
	}
	return ops
}

func assertSecurityHeaders(t *testing.T, r response, where string) {
	t.Helper()
	for k, want := range httpx.SecurityHeaders {
		if got := r.Header.Get(k); got != want {
			t.Errorf("%s: %s = %q, want %q", where, k, got, want)
		}
	}
	if r.Header.Get("X-Request-ID") == "" {
		t.Errorf("%s: no X-Request-ID", where)
	}
	for _, k := range []string{"Server", "X-Powered-By"} {
		if r.Header.Get(k) != "" {
			t.Errorf("%s: %s present", where, k)
		}
	}
}

func TestEveryOperationRequiresAuthenticationAndSendsSecurityHeaders(t *testing.T) {
	expired := newUser(t, func(c jwt.MapClaims) { c["exp"] = time.Now().Add(-time.Minute).Unix() })
	foreign := newUser(t, func(c jwt.MapClaims) { c["iss"] = "https://evil.test" })
	for _, op := range allOperations(t) {
		for name, as := range map[string]*user{"no token": nil, "expired token": &expired, "foreign issuer": &foreign} {
			r := do(t, req{method: op.method, path: op.path, as: as, idem: uuid.NewString(), body: map[string]any{}})
			where := op.id + " with " + name
			if r.Status != http.StatusUnauthorized {
				t.Errorf("%s: status %d, want 401", where, r.Status)
				continue
			}
			r.problem(t)
			assertSecurityHeaders(t, r, where)
		}
	}
}

func TestStaffOperationsRejectUsersWithoutTheRole(t *testing.T) {
	// Fresh users for each operation, so the per-user rate limit is never
	// what answers.
	wrongRole := map[string]string{
		authz.RoleFinance:   authz.RoleAdmin,
		authz.RoleAdmin:     authz.RoleFinance,
		authz.RoleModerator: authz.RoleAdmin,
		authz.RoleSupport:   authz.RoleModerator,
		authz.RoleAds:       authz.RoleSupport,
	}
	bodies := map[string]any{
		"requestPayout":          payoutBody(uuid.New(), 100),
		"createConnector":        map[string]any{"name": "x", "kind": "bank"},
		"createConnectorVersion": map[string]any{"base_url": "https://b.example", "settings": map[string]any{}, "secret_refs": map[string]any{}},
		"decideReport":           map[string]any{"status": "no_violation"},
		"updateHelpdeskTicket":   map[string]any{"priority": "urgent"},
		"replyHelpdeskTicket":    map[string]any{"body": "Hello"},
		"createAdvertiser":       map[string]any{"name": "Acme", "category": "food", "country": "US", "account_id": uuid.NewString()},
		"decideAdvertiserKyb":    map[string]any{"status": "verified"},
		"createCampaign":         campaignBody(uuid.New(), uuid.New()),
		"reviewCampaign":         map[string]any{"decision": "approve"},
		"stopLiveStream":         map[string]any{"reason": "Dangerous activity"},
		"actOnAccount":           map[string]any{"action": "strike", "reason": "Spam"},
		"removeVideo":            map[string]any{"reason": "Spam"},
		"restoreVideo":           map[string]any{"reason": "Appeal upheld"},
		"decideAppeal":           map[string]any{"outcome": "uphold", "note": "Policy applies"},
		"createRule":             map[string]any{"name": "x", "enabled": false, "kind": "link", "surfaces": []string{"comment"}, "action": "block"},
		"updateRule":             map[string]any{"name": "x", "enabled": false, "kind": "link", "surfaces": []string{"comment"}, "action": "block"},
		"testRules":              map[string]any{"text": "hello"},
		"createKeywordList":      map[string]any{"code": "KW-X", "name": "x", "terms": []string{}},
		"updateKeywordList":      map[string]any{"name": "x", "terms": []string{}},
		"blockDomain":            map[string]any{"reason": "Spam"},
	}
	checked := 0
	for _, op := range allOperations(t) {
		if len(op.roles) == 0 {
			continue
		}
		plain := newUser(t, withMFA(time.Minute))
		other := newUser(t, withRoles(wrongRole[op.roles[0]]), withMFA(time.Minute))
		for _, as := range []user{plain, other} {
			var body any
			if b, ok := bodies[op.id]; ok {
				body = b
			}
			r := do(t, req{method: op.method, path: op.path, as: &as, idem: uuid.NewString(), body: body})
			if r.Status != http.StatusForbidden {
				t.Errorf("%s: status %d, want 403: %s", op.id, r.Status, r.Body)
				continue
			}
			r.problem(t)
			assertSecurityHeaders(t, r, op.id)
		}
		checked++
	}
	if checked != len(staffOnly) {
		t.Fatalf("checked %d staff operations, want %d (is staffOnly out of date?)", checked, len(staffOnly))
	}
}

// Authorization lives in the services, so calling them directly, as a
// misrouted internal caller would, is refused too.
func TestServicesAuthorizeWithoutTheHTTPLayer(t *testing.T) {
	ctx := authz.WithPrincipal(context.Background(), authz.Principal{UserID: uuid.New()})
	pay := payments.New(pool, authz.StepUpPolicy{ACR: "mfa", MaxAge: 5 * time.Minute})
	ints := integrations.New(pool)
	var p *httpx.Problem
	if _, err := pay.RequestPayout(ctx, payments.PayoutRequest{PayeeID: uuid.New(), Amount: payments.Money{Currency: "USD", MinorUnits: 1}}); !errors.As(err, &p) || p.Status != 403 {
		t.Errorf("payments without role: %v", err)
	}
	if _, err := ints.Create(ctx, "x", "bank"); !errors.As(err, &p) || p.Status != 403 {
		t.Errorf("integrations without role: %v", err)
	}
	if _, err := ints.List(context.Background(), nil, 10); !errors.As(err, &p) || p.Status != 401 {
		t.Errorf("integrations anonymous: %v", err)
	}
}

func TestSecurityHeadersOnSuccessAndNonAPIResponses(t *testing.T) {
	u := newUser(t)
	assertSecurityHeaders(t, do(t, req{method: "GET", path: "/v1/users/me", as: &u}), "GET /v1/users/me")
	assertSecurityHeaders(t, do(t, req{method: "GET", path: "/healthz"}), "GET /healthz")
	assertSecurityHeaders(t, do(t, req{method: "GET", path: "/nope"}), "unknown route")
}

func TestRateLimitHeadersAnd429(t *testing.T) {
	u := newUser(t)
	var last response
	for i := 1; i <= rateLimit; i++ {
		last = do(t, req{method: "GET", path: "/v1/feed?limit=1", as: &u})
		expect(t, last, 200)
		if got := last.Header.Get("RateLimit-Remaining"); got != strconv.Itoa(rateLimit-i) {
			t.Fatalf("request %d: RateLimit-Remaining = %q", i, got)
		}
	}
	if last.Header.Get("RateLimit-Limit") != strconv.Itoa(rateLimit) || last.Header.Get("RateLimit-Reset") == "" {
		t.Fatalf("headers: %v", last.Header)
	}
	r := do(t, req{method: "GET", path: "/v1/feed", as: &u})
	expect(t, r, 429)
	if r.problem(t).Status != 429 || r.Header.Get("Retry-After") == "" || r.Header.Get("RateLimit-Remaining") != "0" {
		t.Fatalf("429 headers: %v", r.Header)
	}
	assertSecurityHeaders(t, r, "429")
	// Another user is unaffected.
	other := newUser(t)
	expect(t, do(t, req{method: "GET", path: "/v1/feed", as: &other}), 200)
}

func TestCORSAllowsOnlyListedOrigins(t *testing.T) {
	preflight := func(origin string) response {
		return do(t, req{method: "OPTIONS", path: "/v1/users/me", headers: map[string]string{
			"Origin": origin, "Access-Control-Request-Method": "GET", "Access-Control-Request-Headers": "authorization",
		}})
	}
	ok := preflight(portalOrigin)
	expect(t, ok, 204)
	if ok.Header.Get("Access-Control-Allow-Origin") != portalOrigin || ok.Header.Get("Access-Control-Allow-Credentials") != "true" ||
		!strings.Contains(ok.Header.Get("Access-Control-Allow-Headers"), "Idempotency-Key") {
		t.Fatalf("allowed preflight headers: %v", ok.Header)
	}
	bad := preflight("https://evil.example")
	expect(t, bad, 403)
	if bad.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("disallowed origin echoed")
	}

	u := newUser(t)
	r := do(t, req{method: "GET", path: "/v1/users/me", as: &u, headers: map[string]string{"Origin": portalOrigin}})
	expect(t, r, 200)
	if r.Header.Get("Access-Control-Allow-Origin") != portalOrigin || r.Header.Get("Access-Control-Allow-Origin") == "*" {
		t.Fatalf("ACAO = %q", r.Header.Get("Access-Control-Allow-Origin"))
	}
	r = do(t, req{method: "GET", path: "/v1/users/me", as: &u, headers: map[string]string{"Origin": "https://evil.example"}})
	if r.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("evil origin allowed")
	}
}
