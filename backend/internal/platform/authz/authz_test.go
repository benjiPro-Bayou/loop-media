package authz

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

func newVerifier(t *testing.T) (*JWTVerifier, *rsa.PrivateKey) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	v := &JWTVerifier{
		Keyfunc:  func(*jwt.Token) (any, error) { return &key.PublicKey, nil },
		Issuer:   "https://id.test/realms/loop",
		Audience: "core-api",
	}
	return v, key
}

func sign(t *testing.T, key *rsa.PrivateKey, method jwt.SigningMethod, claims jwt.MapClaims) string {
	t.Helper()
	tok := jwt.NewWithClaims(method, claims)
	var k any = key
	if method == jwt.SigningMethodHS256 {
		k = []byte("shared")
	}
	s, err := tok.SignedString(k)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func baseClaims(sub string) jwt.MapClaims {
	return jwt.MapClaims{
		"iss": "https://id.test/realms/loop", "aud": "core-api", "sub": sub,
		"exp": time.Now().Add(10 * time.Minute).Unix(), "preferred_username": "mei",
		"realm_access": map[string]any{"roles": []string{"finance"}}, "acr": "mfa",
		"auth_time": time.Now().Unix(),
	}
}

func TestJWTVerifier(t *testing.T) {
	v, key := newVerifier(t)
	sub := uuid.NewString()

	p, err := v.Verify(context.Background(), sign(t, key, jwt.SigningMethodRS256, baseClaims(sub)))
	if err != nil {
		t.Fatalf("valid token rejected: %v", err)
	}
	if p.UserID.String() != sub || !p.HasRole(RoleFinance) || p.ACR != "mfa" || p.Username != "mei" {
		t.Fatalf("principal = %+v", p)
	}

	for name, mutate := range map[string]func(jwt.MapClaims){
		"wrong issuer":   func(c jwt.MapClaims) { c["iss"] = "https://evil.test" },
		"wrong audience": func(c jwt.MapClaims) { c["aud"] = "other" },
		"expired":        func(c jwt.MapClaims) { c["exp"] = time.Now().Add(-time.Minute).Unix() },
		"no expiry":      func(c jwt.MapClaims) { delete(c, "exp") },
		"non-uuid sub":   func(c jwt.MapClaims) { c["sub"] = "admin" },
	} {
		c := baseClaims(sub)
		mutate(c)
		if _, err := v.Verify(context.Background(), sign(t, key, jwt.SigningMethodRS256, c)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := v.Verify(context.Background(), sign(t, key, jwt.SigningMethodHS256, baseClaims(sub))); err == nil {
		t.Error("HS256 token accepted")
	}
	none, _ := jwt.NewWithClaims(jwt.SigningMethodNone, baseClaims(sub)).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if _, err := v.Verify(context.Background(), none); err == nil {
		t.Error("alg=none token accepted")
	}
}

func TestMiddlewareRejectsMissingAndBadTokens(t *testing.T) {
	v, key := newVerifier(t)
	reached := false
	h := Middleware(v)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, err := FromContext(r.Context())
		reached = err == nil
	}))
	for _, auth := range []string{"", "Basic abc", "Bearer ", "Bearer not.a.jwt"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized || rec.Header().Get("Content-Type") != "application/problem+json" {
			t.Errorf("auth %q: status %d", auth, rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+sign(t, key, jwt.SigningMethodRS256, baseClaims(uuid.NewString())))
	h.ServeHTTP(rec, req)
	if !reached {
		t.Fatalf("valid token did not reach handler: %d", rec.Code)
	}
}

func TestRequireRoleAndStepUp(t *testing.T) {
	now := time.Now()
	p := Principal{UserID: uuid.New(), Roles: []string{RoleFinance}, ACR: "mfa", AuthTime: now.Add(-time.Minute)}
	ctx := WithPrincipal(context.Background(), p)
	if _, err := RequireRole(ctx, RoleFinance); err != nil {
		t.Fatal(err)
	}
	var prob *httpx.Problem
	if _, err := RequireRole(ctx, RoleAdmin); !errors.As(err, &prob) || prob.Status != 403 {
		t.Fatalf("admin role: %v", err)
	}
	if _, err := FromContext(context.Background()); !errors.As(err, &prob) || prob.Status != 401 {
		t.Fatalf("anonymous: %v", err)
	}
	policy := StepUpPolicy{ACR: "mfa", MaxAge: 5 * time.Minute, Now: func() time.Time { return now }}
	if err := policy.Check(p); err != nil {
		t.Fatalf("fresh MFA rejected: %v", err)
	}
	stale := p
	stale.AuthTime = now.Add(-10 * time.Minute)
	noMFA := p
	noMFA.ACR = "password"
	for name, q := range map[string]Principal{"stale": stale, "no mfa": noMFA} {
		if err := policy.Check(q); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}
