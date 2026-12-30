// Package integration runs core-api end to end against a real PostgreSQL,
// NATS JetStream and OpenSearch in containers (testcontainers). Object storage is
// faked; everything else (router, validation, auth, idempotency, modules,
// SQL, outbox relay, event consumers) is real.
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
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/redis/go-redis/v9"
	"github.com/testcontainers/testcontainers-go"
	tcnats "github.com/testcontainers/testcontainers-go/modules/nats"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/admin"
	"github.com/benjipro-bayou/loop-media/backend/internal/ads"
	"github.com/benjipro-bayou/loop-media/backend/internal/analytics"
	"github.com/benjipro-bayou/loop-media/backend/internal/audit"
	"github.com/benjipro-bayou/loop-media/backend/internal/coins"
	"github.com/benjipro-bayou/loop-media/backend/internal/content"
	"github.com/benjipro-bayou/loop-media/backend/internal/erasure"
	"github.com/benjipro-bayou/loop-media/backend/internal/feed"
	"github.com/benjipro-bayou/loop-media/backend/internal/helpdesk"
	"github.com/benjipro-bayou/loop-media/backend/internal/identity"
	"github.com/benjipro-bayou/loop-media/backend/internal/integrations"
	"github.com/benjipro-bayou/loop-media/backend/internal/live"
	"github.com/benjipro-bayou/loop-media/backend/internal/messages"
	"github.com/benjipro-bayou/loop-media/backend/internal/moderation"
	"github.com/benjipro-bayou/loop-media/backend/internal/moderation/rules"
	"github.com/benjipro-bayou/loop-media/backend/internal/notifications"
	"github.com/benjipro-bayou/loop-media/backend/internal/payments"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/apidocs"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/db"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/migrate"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/storage"
	"github.com/benjipro-bayou/loop-media/backend/internal/realtime"
	"github.com/benjipro-bayou/loop-media/backend/internal/search"
	"github.com/benjipro-bayou/loop-media/backend/internal/shop"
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
	// mediaBase is the public media URL tests expect in playback URLs.
	mediaBase = "https://media.loop.test"
)

var (
	// rankingOff switches the For You ranking off (tests that need time order).
	rankingOff atomic.Bool
	pool       *pgxpool.Pool
	server     *httptest.Server
	signKey    *rsa.PrivateKey
	objects    = &fakeObjects{sizes: map[string]int64{}}
	// deps is how server was built; tests that need a differently
	// configured server (contract_test.go) start from a copy.
	deps api.RouterDeps
	// limiterClient is the Redis client behind deps.RateLimiter.
	limiterClient *redis.Client
	// jetStream is the test NATS server's JetStream, with the LOOP stream.
	jetStream jetstream.JetStream
	// searchAddr is the test OpenSearch node's base URL.
	searchAddr string
	// loki is a fake Loki query API behind deps.Services.Logs.
	loki = &fakeLoki{}
	// directory is a fake Keycloak admin API behind deps.Services.Roles.
	directory = newFakeDirectory()
	// liveHub holds the event streams (ADR 0032).
	liveHub *realtime.Hub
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

	// NATS JetStream with the relay and consumers running, as in core-api.
	nc, err := tcnats.Run(ctx, "nats:2.12-alpine")
	if err != nil {
		panic(err)
	}
	defer func() { _ = nc.Terminate(ctx) }()
	natsURL, err := nc.ConnectionString(ctx)
	if err != nil {
		panic(err)
	}
	conn, err := nats.Connect(natsURL)
	if err != nil {
		panic(err)
	}
	defer conn.Close()
	js, err := jetstream.New(conn)
	if err != nil {
		panic(err)
	}
	if _, err := events.EnsureStream(ctx, js); err != nil {
		panic(err)
	}
	// A plain container rather than the opensearch module, which asks for
	// an unlimited memlock rlimit that some hosts refuse.
	osc, err := testcontainers.Run(ctx, "opensearchproject/opensearch:3.10.1",
		testcontainers.WithEnv(map[string]string{
			"discovery.type": "single-node", "DISABLE_SECURITY_PLUGIN": "true", "DISABLE_INSTALL_DEMO_CONFIG": "true",
			"OPENSEARCH_JAVA_OPTS": "-Xms512m -Xmx512m",
		}),
		testcontainers.WithExposedPorts("9200/tcp"),
		testcontainers.WithWaitStrategy(wait.ForHTTP("/_cluster/health").WithPort("9200/tcp").WithStartupTimeout(3*time.Minute)),
	)
	if err != nil {
		panic(err)
	}
	defer func() { _ = osc.Terminate(ctx) }()
	searchURL, err := osc.PortEndpoint(ctx, "9200/tcp", "http")
	if err != nil {
		panic(err)
	}
	searchAddr = searchURL
	searchClient, err := search.NewClient(search.ClientConfig{URL: searchURL})
	if err != nil {
		panic(err)
	}
	if err := search.EnsureIndexes(ctx, searchClient); err != nil {
		panic(err)
	}
	bg, stopBG := context.WithCancel(ctx)
	defer stopBG()
	jetStream = js

	signKey, err = rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	verifier := &authz.JWTVerifier{
		Keyfunc: func(*jwt.Token) (any, error) { return &signKey.PublicKey, nil },
		Issuer:  issuer, Audience: "core-api",
	}
	// TTL 0: tests see rule changes at once.
	filter := rules.NewEngine(pool, 0)
	var soc social.Service // set below; content asks it about friends (ADR 0045)
	settings := users.SettingsReader(pool)
	videos := content.New(pool, objects, content.Config{Bucket: "quarantine", MaxBytes: 100 << 20, URLTTL: 15 * time.Minute, Filter: filter, Friends: func(ctx context.Context, a, b uuid.UUID) (bool, error) {
		ab, err := soc.Follows(ctx, a, b)
		if err != nil || !ab {
			return false, err
		}
		return soc.Follows(ctx, b, a)
	}, Settings: settings, Blocked: func(ctx context.Context, a, b uuid.UUID) (bool, error) {
		return soc.Blocked(ctx, a, b)
	}, Hidden: func(ctx context.Context, viewer uuid.UUID, owners []uuid.UUID) ([]uuid.UUID, error) {
		return soc.HiddenFrom(ctx, viewer, owners)
	}})
	stepUp := authz.StepUpPolicy{ACR: "mfa", MaxAge: 5 * time.Minute}
	people := users.New(pool, users.WithFilter(filter), users.WithPhotos(shopImages))
	soc = social.New(pool, videos, people, filter, social.WithSettings(settings))
	audience := notifications.Audience{Settings: settings, Follows: soc.Follows, Blocked: soc.Blocked, PostFollowers: soc.PostFollowers,
		Handles: func(ctx context.Context, h []string) (map[string]uuid.UUID, error) {
			return users.IDsByHandles(ctx, pool, h)
		}}
	// Short streams, so contract runs and tests never wait long on one.
	liveHub = realtime.NewHub()
	liveHub.MaxAge = 5 * time.Second
	if _, err := liveHub.Subscribe(conn); err != nil {
		panic(err)
	}
	notifier := realtime.NATSNotifier{Conn: conn}
	notes := notifications.New(pool, notifications.WithNotifier(notifier), notifications.WithAudience(audience))
	go (&events.Relay{Pool: pool, JS: js, Interval: 50 * time.Millisecond}).Run(bg)
	go func() { _ = events.Consume(bg, js, "notifications", notifications.Subjects, notes.Handle) }()
	go func() {
		_ = events.Consume(bg, js, "moderation-safety", moderation.SafetySubjects, moderation.SafetyHandler(pool))
	}()
	go func() {
		_ = events.Consume(bg, js, "moderation-surge", moderation.SurgeSubjects, moderation.SurgeHandler(pool))
	}()
	go func() {
		_ = events.Consume(bg, js, "content-media", content.MediaSubjects, content.MediaHandler(pool, testHold, func(ctx context.Context, id uuid.UUID) (string, error) { return users.Handle(ctx, pool, id) }))
	}()
	finder := search.New(searchClient, people, videos, soc)
	go func() { _ = events.Consume(bg, js, "search-indexer", search.Subjects, finder.Handle) }()
	stats := analytics.New(pool, videos, people)
	go func() { _ = events.Consume(bg, js, "analytics", analytics.Subjects, stats.Handle) }()
	deadLetters := admin.NewDeadLetters(pool, js, stepUp)
	go func() {
		_ = events.Consume(bg, js, events.DeadLetterConsumer, []string{events.DeadLetterSubject}, deadLetters.Handle)
	}()
	// TTL 0: tests see standing changes at once.
	standingCache := moderation.NewStandingCache(pool, 0)
	streams := liveSvc(stepUp, live.Deps{People: people, Strikes: standingCache, Follows: soc, Blocks: soc})
	market := shop.New(pool, stepUp, shopImages, shop.WithPayments(shop.CoinsProvider{P: fakePay}), shop.WithPinTargets(pinTargets(videos, streams)))
	closures = &erasure.Service{Pool: pool, Deps: erasure.Deps{Accounts: signIns, Photos: shopImages}}
	deps = api.RouterDeps{
		MediaBaseURL: mediaBase,
		Services: api.Services{
			Users:    people,
			Closures: closures,
			Content:  videos,
			Feed: feed.New(videos, feed.Deps{Ads: ads.NewServer(pool), Reports: standingCache,
				Ranking: &feed.Ranking{Social: soc, Views: stats, Prefs: feed.UserPrefs(people), ShareFor: 0, Off: rankingOff.Load}}),
			Social:        soc,
			Moderation:    moderation.New(pool, videos, people, soc, stepUp, standingCache),
			Notifications: notes,
			Messages:      messages.New(pool, people, soc, filter, messages.WithNotifier(notifier), messages.WithSettings(settings)),
			Events:        liveHub,
			Rules:         rules.NewAdmin(filter, stepUp),
			DeadLetters:   deadLetters,
			Logs:          mustLogs(admin.NewLogs(admin.LokiConfig{URL: httptest.NewServer(loki.handler()).URL}, stepUp)),
			Health:        mustHealth(admin.NewHealth(admin.PrometheusConfig{URL: httptest.NewServer(fakeProm()).URL}, healthProbes(searchClient))),
			Payments:      payments.New(pool, stepUp),
			Coins: coins.New(pool, stepUp, fakePay, coins.WithPlay(fakePlay), coins.WithStreams(streams), coins.WithEarningsHold(giftHold), coins.WithOtherCheckouts(shop.CoinsWebhooks(market)),
				coins.WithCommentGifts(coins.CommentGifting{
					Comment: func(ctx context.Context, id uuid.UUID) (coins.GiftedComment, error) {
						c, v, err := soc.Comment(ctx, id)
						return coins.GiftedComment{AuthorID: c.AuthorID, VideoID: c.VideoID, VideoCreatorID: v.CreatorID}, err
					},
					Age: testAge,
				}),
				coins.WithNewAccountLimit(coins.DefaultNewAccountAge, coins.DefaultNewAccountCoins, func(ctx context.Context, id uuid.UUID) (time.Time, error) {
					return users.CreatedAt(ctx, pool, id)
				})),
			Shop:         market,
			Integrations: integrations.New(pool),
			Audit:        audit.Trail{Pool: pool, StepUp: stepUp},
			Helpdesk:     helpdesk.New(pool, stepUp),
			Ads:          ads.New(pool, videos, people, stepUp, ads.WithAlcoholBlockedCountries([]string{"SA"})),
			Live:         streams,
			Analytics:    stats,
			Roles:        identity.New(pool, directory, stepUp),
			Search:       finder,
		},
		Verifier:    verifier,
		Standing:    standingCache.Lookup,
		Closed:      closures.Closed,
		Idempotency: &httpx.PGIdempotencyStore{Pool: pool},
		RateLimiter: &httpx.RedisRateLimiter{Client: rdb, Limit: rateLimit, Window: time.Minute, Prefix: "rl:test:"},
		Docs:        apidocs.Policy{Roles: []string{authz.RoleStaff, authz.RoleAdmin}, ACR: "mfa"},
		CORS:        httpx.NewCORS([]string{portalOrigin}),
		Ready:       pool.Ping,
	}
	deps.PaymentWebhooks = coins.WebhookHandler(deps.Services.Coins, fakePay)
	phoneSignup = identity.NewPhoneSignup(pool, identity.PhoneSignupConfig{SMS: fakeSMS, Accounts: directory})
	deps.PhoneSignup = phoneSignup.Handler()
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
		"acr": "password", "auth_time": time.Now().Add(-time.Hour).Unix(), "birthdate": "1990-05-17",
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

// liveSvc is the live module as the API tests see it: an ingest URL is
// configured, no media server API (stops only refuse reconnects).
// LIVE eligibility applies with the production age rules, except the
// account age (test accounts are minutes old; see TestLiveEligibility).
func liveSvc(stepUp authz.StepUpPolicy, deps live.Deps) live.Service {
	return live.New(pool, live.Config{IngestURL: "rtmp://ingest.test:1935/app", PlaybackURL: "http://live.test", MinAge: live.DefaultMinAge,
		TicketKey: []byte("integration-ticket-key")}, nil, stepUp, deps)
}

func mustLogs(l admin.Logs, err error) admin.Logs {
	if err != nil {
		panic(err)
	}
	return l
}

// pinTargets lets the Shop check who made a video or LIVE stream before a
// product is pinned on it.
func pinTargets(videos content.Service, streams live.Service) shop.PinTargets {
	return shop.PinTargets{
		VideoCreator: func(ctx context.Context, id uuid.UUID) (uuid.UUID, error) {
			v, err := videos.Get(ctx, id)
			return v.CreatorID, err
		},
		StreamCreator: func(ctx context.Context, id uuid.UUID) (uuid.UUID, error) {
			s, err := streams.Get(ctx, id)
			return s.CreatorID, err
		},
	}
}
