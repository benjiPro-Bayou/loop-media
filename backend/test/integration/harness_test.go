// Package integration runs core-api end to end against a real PostgreSQL
// in a container (testcontainers). Object storage is faked; everything
// else (router, validation, auth, idempotency, modules, SQL) is real.
package integration

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/content"
	"github.com/benjipro-bayou/loop-media/backend/internal/feed"
	"github.com/benjipro-bayou/loop-media/backend/internal/integrations"
	"github.com/benjipro-bayou/loop-media/backend/internal/moderation"
	"github.com/benjipro-bayou/loop-media/backend/internal/payments"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/apidocs"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/db"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/migrate"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/storage"
	"github.com/benjipro-bayou/loop-media/backend/internal/social"
	"github.com/benjipro-bayou/loop-media/backend/internal/users"
)

const (
	issuer = "https://id.test/realms/loop"
	// rateLimit is low enough for a test to exhaust, high enough for the
	// heaviest single-user test.
	rateLimit = 40
	// portalOrigin is the one browser origin allowed by CORS in tests.
	portalOrigin = "https://admin.loop.test"
)

var (
	pool    *pgxpool.Pool
	server  *httptest.Server
	signKey *rsa.PrivateKey
	objects = &fakeObjects{sizes: map[string]int64{}}
	// deps is how server was built; tests that need a differently
	// configured server (contract_test.go) start from a copy.
	deps api.RouterDeps
	// limiterClient is the Redis client behind deps.RateLimiter.
	limiterClient *redis.Client
)

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	ctx := context.Background()
	pg, err := tcpostgres.Run(ctx, "postgres:16-alpine",
		tcpostgres.WithDatabase("loop"), tcpostgres.WithUsername("loop"), tcpostgres.WithPassword("loop-test-only"),
		testcontainers.WithWaitStrategy(wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(60*time.Second)),
	)
	if err != nil {
		panic(err)
	}
	defer func() { _ = pg.Terminate(ctx) }()
	dsn, err := pg.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		panic(err)
	}
	if err := migrate.Up(ctx, dsn); err != nil {
		panic(err)
	}
	rc, err := tcredis.Run(ctx, "redis:7-alpine")
	if err != nil {
		panic(err)
	}
	defer func() { _ = rc.Terminate(ctx) }()
	redisURL, err := rc.ConnectionString(ctx)
	if err != nil {
		panic(err)
	}
	ropts, err := redis.ParseURL(redisURL)
	if err != nil {
		panic(err)
	}
	rdb := redis.NewClient(ropts)
	defer rdb.Close()
	limiterClient = rdb

	pool, err = db.Open(ctx, dsn)
	if err != nil {
		panic(err)
	}
	defer pool.Close()

	signKey, err = rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	verifier := &authz.JWTVerifier{
		Keyfunc: func(*jwt.Token) (any, error) { return &signKey.PublicKey, nil },
		Issuer:  issuer, Audience: "core-api",
	}
	videos := content.New(pool, objects, content.Config{Bucket: "quarantine", MaxBytes: 100 << 20, URLTTL: 15 * time.Minute})
	stepUp := authz.StepUpPolicy{ACR: "mfa", MaxAge: 5 * time.Minute}
	people := users.New(pool)
	soc := social.New(pool, videos, people)
	deps = api.RouterDeps{
		Services: api.Services{
			Users:        people,
			Content:      videos,
			Feed:         feed.New(videos),
			Social:       soc,
			Moderation:   moderation.New(pool, videos, people, soc, stepUp),
			Payments:     payments.New(pool, stepUp),
			Integrations: integrations.New(pool),
		},
		Verifier:    verifier,
		Idempotency: &httpx.PGIdempotencyStore{Pool: pool},
		RateLimiter: &httpx.RedisRateLimiter{Client: rdb, Limit: rateLimit, Window: time.Minute, Prefix: "rl:test:"},
		Docs:        apidocs.Policy{Roles: []string{authz.RoleStaff, authz.RoleAdmin}, ACR: "mfa"},
		CORS:        httpx.NewCORS([]string{portalOrigin}),
		Ready:       pool.Ping,
	}
	h, err := api.NewRouter(deps)
	if err != nil {
		panic(err)
	}
	server = httptest.NewServer(h)
	defer server.Close()
	return m.Run()
}

// fakeObjects stands in for MinIO: tests "upload" by setting a size.
type fakeObjects struct {
	mu    sync.Mutex
	sizes map[string]int64
}

func (f *fakeObjects) PresignPut(_ context.Context, bucket, key, ct string, size int64, ttl time.Duration) (storage.PresignedPut, error) {
	return storage.PresignedPut{URL: "https://minio.test/" + bucket + "/" + key, RequiredHeaders: map[string]string{"Content-Type": ct}, ExpiresAt: time.Now().Add(ttl)}, nil
}

func (f *fakeObjects) Size(_ context.Context, _, key string) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.sizes[key]
	if !ok {
		return 0, storage.ErrNotFound
	}
	return s, nil
}

func (f *fakeObjects) put(key string, size int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sizes[key] = size
}

// user is a test caller with a signed token.
type user struct {
	ID    uuid.UUID
	token string
}

type userOpt = func(jwt.MapClaims)

func withRoles(roles ...string) userOpt {
	return func(c jwt.MapClaims) { c["realm_access"] = map[string]any{"roles": roles} }
}

func withMFA(age time.Duration) userOpt {
	return func(c jwt.MapClaims) { c["acr"] = "mfa"; c["auth_time"] = time.Now().Add(-age).Unix() }
}

func newUser(t *testing.T, opts ...userOpt) user {
	t.Helper()
	id := uuid.New()
	c := jwt.MapClaims{
		"iss": issuer, "aud": "core-api", "sub": id.String(),
		"exp": time.Now().Add(10 * time.Minute).Unix(), "preferred_username": "u" + id.String()[:8], "name": "Test User",
		"acr": "password", "auth_time": time.Now().Add(-time.Hour).Unix(),
	}
	for _, o := range opts {
		o(c)
	}
	s, err := jwt.NewWithClaims(jwt.SigningMethodRS256, c).SignedString(signKey)
	if err != nil {
		t.Fatal(err)
	}
	return user{ID: id, token: s}
}

type response struct {
	Status int
	Header http.Header
	Body   []byte
}

func (r response) json(t *testing.T, v any) {
	t.Helper()
	if err := json.Unmarshal(r.Body, v); err != nil {
		t.Fatalf("decode %s: %v", r.Body, err)
	}
}

func (r response) problem(t *testing.T) httpx.Problem {
	t.Helper()
	if ct := r.Header.Get("Content-Type"); ct != "application/problem+json" {
		t.Fatalf("content type %q, body %s", ct, r.Body)
	}
	var p httpx.Problem
	r.json(t, &p)
	return p
}

type req struct {
	method, path string
	as           *user
	body         any
	raw          string // sent as-is when set, instead of body
	idem         string
	headers      map[string]string
}

func do(t *testing.T, rq req) response {
	t.Helper()
	var body io.Reader
	if rq.body != nil {
		b, err := json.Marshal(rq.body)
		if err != nil {
			t.Fatal(err)
		}
		body = bytes.NewReader(b)
	}
	if rq.raw != "" {
		body = strings.NewReader(rq.raw)
	}
	r, err := http.NewRequest(rq.method, server.URL+rq.path, body)
	if err != nil {
		t.Fatal(err)
	}
	if rq.body != nil || rq.raw != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	if rq.as != nil {
		r.Header.Set("Authorization", "Bearer "+rq.as.token)
	}
	if rq.idem != "" {
		r.Header.Set("Idempotency-Key", rq.idem)
	}
	for k, v := range rq.headers {
		r.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return response{Status: resp.StatusCode, Header: resp.Header, Body: b}
}

func expect(t *testing.T, r response, status int) {
	t.Helper()
	if r.Status != status {
		t.Fatalf("status %d, want %d: %s", r.Status, status, r.Body)
	}
}

func outboxCount(t *testing.T, subject, key, value string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM platform.outbox WHERE subject = $1 AND payload->>$2 = $3`, subject, key, value).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
