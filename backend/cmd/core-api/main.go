// Command core-api serves the Loop public and staff API (modular monolith:
// identity, users, content, social, moderation, admin, help desk).
package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/MicahParks/keyfunc/v3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/redis/go-redis/v9"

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
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/config"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/db"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/mail"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/push"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/secrets"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/storage"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/telemetry"
	"github.com/benjipro-bayou/loop-media/backend/internal/realtime"
	"github.com/benjipro-bayou/loop-media/backend/internal/search"
	"github.com/benjipro-bayou/loop-media/backend/internal/shop"
	"github.com/benjipro-bayou/loop-media/backend/internal/social"
	"github.com/benjipro-bayou/loop-media/backend/internal/users"
)

func main() {
	slog.SetDefault(slog.New(telemetry.TraceLogHandler{Handler: slog.NewJSONHandler(os.Stdout, nil)}))
	// "core-api healthcheck" is the container health probe: the image has
	// no shell or curl.
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}
	// "core-api audit-verify" walks the audit hash chain and exits 1 if it
	// is broken (run it from a scheduled job in the core-api container).
	if len(os.Args) > 1 && os.Args[1] == "audit-verify" {
		os.Exit(auditVerify())
	}
	// "core-api search-reindex" writes user.created and video.published
	// again for every profile and published video; the running core-api
	// relays them and the search-indexer rebuilds the indexes from them.
	if len(os.Args) > 1 && os.Args[1] == "search-reindex" {
		os.Exit(searchReindex())
	}
	if err := run(); err != nil {
		slog.Error("core-api stopped", "err", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := config.LoadCoreAPI()
	if err != nil {
		return err
	}
	stopTracing, err := telemetry.SetupTracing(ctx, "core-api")
	if err != nil {
		return err
	}
	defer func() {
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = stopTracing(sctx)
	}()
	dsn, err := secrets.ReadFile(cfg.DBDSNFile)
	if err != nil {
		return err
	}
	pool, err := db.Open(ctx, dsn)
	if err != nil {
		return err
	}
	defer pool.Close()

	ak, err := secrets.ReadFile(cfg.S3AccessKeyFile)
	if err != nil {
		return err
	}
	sk, err := secrets.ReadFile(cfg.S3SecretKeyFile)
	if err != nil {
		return err
	}
	s3 := storage.MinIOConfig{Endpoint: cfg.S3Endpoint, Secure: cfg.S3Secure, AccessKey: ak, SecretKey: sk, Region: cfg.S3Region}
	if cfg.S3PublicURL != "" {
		pub, err := url.Parse(cfg.S3PublicURL)
		if err != nil || pub.Host == "" {
			return fmt.Errorf("config: LOOP_S3_PUBLIC_URL %q", cfg.S3PublicURL)
		}
		s3.PublicEndpoint, s3.PublicSecure = pub.Host, pub.Scheme == "https"
	}
	objects, err := storage.NewMinIO(s3)
	if err != nil {
		return err
	}

	redisPass, err := secrets.ReadFile(cfg.RedisPassFile)
	if err != nil {
		return err
	}
	redisTLS := &tls.Config{MinVersion: tls.VersionTLS12}
	if cfg.RedisCAFile != "" {
		pem, err := os.ReadFile(cfg.RedisCAFile)
		if err != nil {
			return err
		}
		redisTLS.RootCAs = x509.NewCertPool()
		if !redisTLS.RootCAs.AppendCertsFromPEM(pem) {
			return fmt.Errorf("config: no certificates in %s", cfg.RedisCAFile)
		}
	}
	rdb := redis.NewClient(&redis.Options{
		Addr: cfg.RedisAddr, Username: cfg.RedisUser, Password: redisPass,
		TLSConfig:   redisTLS,
		ReadTimeout: 50 * time.Millisecond, WriteTimeout: 50 * time.Millisecond, // budget from the communication matrix
	})
	defer rdb.Close()

	// Events: the outbox relay publishes to JetStream, and in-process
	// consumers (notifications) read from it.
	natsPass, err := secrets.ReadFile(cfg.NATSPassFile)
	if err != nil {
		return err
	}
	natsOpts := []nats.Option{nats.Name("core-api"), nats.UserInfo(cfg.NATSUser, natsPass), nats.MaxReconnects(-1)}
	if cfg.NATSCAFile != "" {
		natsOpts = append(natsOpts, nats.RootCAs(cfg.NATSCAFile))
	}
	nc, err := nats.Connect(cfg.NATSURL, natsOpts...)
	if err != nil {
		return fmt.Errorf("nats: %w", err)
	}
	defer nc.Drain() //nolint:errcheck // best effort on shutdown
	js, err := jetstream.New(nc)
	if err != nil {
		return err
	}
	if _, err := events.EnsureStream(ctx, js); err != nil {
		return fmt.Errorf("nats stream: %w", err)
	}

	// JWKS is cached and refreshed in the background; the last good keys
	// are kept if Keycloak is unreachable.
	jwks, err := keyfunc.NewDefaultCtx(ctx, []string{cfg.OIDCJWKSURL})
	if err != nil {
		return err
	}
	verifier := &authz.JWTVerifier{Keyfunc: jwks.Keyfunc, Issuer: cfg.OIDCIssuer, Audience: cfg.OIDCAudience, Leeway: 30 * time.Second}

	metrics := telemetry.New()
	go metrics.Watch(ctx, healthChecks(pool)...)

	filter := rules.NewEngine(pool, rules.TTL)
	var soc social.Service // set below; content asks it about friends (ADR 0045)
	settings := users.SettingsReader(pool)
	videos := content.New(pool, objects, content.Config{Bucket: cfg.UploadBucket, MaxBytes: cfg.UploadMaxBytes, URLTTL: cfg.UploadURLTTL, Filter: filter, Friends: func(ctx context.Context, a, b uuid.UUID) (bool, error) {
		return friends(ctx, soc, a, b)
	}, Settings: settings, Blocked: func(ctx context.Context, a, b uuid.UUID) (bool, error) {
		return soc.Blocked(ctx, a, b)
	}, Hidden: func(ctx context.Context, viewer uuid.UUID, owners []uuid.UUID) ([]uuid.UUID, error) {
		return soc.HiddenFrom(ctx, viewer, owners)
	}})
	stepUp := authz.StepUpPolicy{ACR: cfg.StepUpACR, MaxAge: cfg.StepUpMaxAge}
	people := users.New(pool, users.WithFilter(filter), users.WithPhotos(storage.Bucket{Store: objects, Name: cfg.MediaBucket}))
	soc = social.New(pool, videos, people, filter, social.WithSettings(settings))
	// Who may be @mentioned and which pushes users want (ADR 0042).
	audience := notifications.Audience{Settings: settings, Follows: soc.Follows, Blocked: soc.Blocked, PostFollowers: soc.PostFollowers,
		Handles: func(ctx context.Context, h []string) (map[string]uuid.UUID, error) {
			return users.IDsByHandles(ctx, pool, h)
		}}
	standingCache := moderation.NewStandingCache(pool, moderation.StandingTTL)
	streams, liveSecret, err := liveService(pool, cfg, stepUp, live.Deps{People: people, Strikes: standingCache, Follows: soc, Blocks: soc})
	if err != nil {
		return err
	}
	// Live event streams (ADR 0032): any replica's notifier reaches the
	// replica holding the user's open streams through core NATS.
	hub := realtime.NewHub()
	if _, err := hub.Subscribe(nc); err != nil {
		return fmt.Errorf("realtime subscribe: %w", err)
	}
	notifier := realtime.NATSNotifier{Conn: nc}
	notes := notifications.New(pool, notifications.WithNotifier(notifier), notifications.WithAudience(audience))
	searchCfg := search.ClientConfig{URL: cfg.SearchURL, User: cfg.SearchUser, CAFile: cfg.SearchCAFile}
	if cfg.SearchUser != "" {
		if searchCfg.Password, err = secrets.ReadFile(cfg.SearchPassFile); err != nil {
			return err
		}
	}
	searchClient, err := search.NewClient(searchCfg)
	if err != nil {
		return err
	}
	if err := search.EnsureIndexes(ctx, searchClient); err != nil {
		return fmt.Errorf("search indexes: %w", err)
	}
	finder := search.New(searchClient, people, videos, soc)
	go (&events.Relay{Pool: pool, JS: js}).Run(ctx)
	go func() {
		if err := events.Consume(ctx, js, "search-indexer", search.Subjects, finder.Handle); err != nil && !errors.Is(err, events.ErrStopped) {
			slog.Error("search indexer stopped", "err", err)
		}
	}()
	go func() {
		if err := events.Consume(ctx, js, "notifications", notifications.Subjects, notes.Handle); err != nil && !errors.Is(err, events.ErrStopped) {
			slog.Error("notifications consumer stopped", "err", err)
		}
	}()
	stats := analytics.New(pool, videos, people)
	go func() {
		if err := events.Consume(ctx, js, "analytics", analytics.Subjects, stats.Handle); err != nil && !errors.Is(err, events.ErrStopped) {
			slog.Error("analytics consumer stopped", "err", err)
		}
	}()
	adServer := ads.NewServer(pool)
	go purgeExpired(ctx, pool, stats, filter, adServer)
	go publishScheduled(ctx, pool)
	go endDroppedLive(ctx, pool)
	go finishBattles(ctx, streams)
	go func() {
		if err := events.Consume(ctx, js, "content-media", content.MediaSubjects, content.MediaHandler(pool, newAccountHold(pool, cfg.NewAccountHold), func(ctx context.Context, id uuid.UUID) (string, error) { return users.Handle(ctx, pool, id) })); err != nil && !errors.Is(err, events.ErrStopped) {
			slog.Error("media results consumer stopped", "err", err)
		}
	}()
	go func() {
		// Child-safety hash-list matches: open a hotline case, suspend the creator (ADR 0054).
		if err := events.Consume(ctx, js, "moderation-safety", moderation.SafetySubjects, moderation.SafetyHandler(pool)); err != nil && !errors.Is(err, events.ErrStopped) {
			slog.Error("safety matches consumer stopped", "err", err)
		}
	}()
	go func() {
		// Report surges hold a video for review (ADR 0057).
		if err := events.Consume(ctx, js, "moderation-surge", moderation.SurgeSubjects, moderation.SurgeHandler(pool)); err != nil && !errors.Is(err, events.ErrStopped) {
			slog.Error("report surge consumer stopped", "err", err)
		}
	}()
	deadLetters := admin.NewDeadLetters(pool, js, stepUp)
	go func() {
		if err := events.Consume(ctx, js, events.DeadLetterConsumer, []string{events.DeadLetterSubject}, deadLetters.Handle); err != nil && !errors.Is(err, events.ErrStopped) {
			slog.Error("dead-letters consumer stopped", "err", err)
		}
	}()
	logs, err := admin.NewLogs(admin.LokiConfig{URL: cfg.LokiURL, CAFile: cfg.LokiCAFile, Tenant: cfg.LokiTenant}, stepUp)
	if err != nil {
		return err
	}
	healthChecker, err := admin.NewHealth(admin.PrometheusConfig{URL: cfg.PrometheusURL, CAFile: cfg.PrometheusCAFile}, []admin.Probe{
		admin.DatabaseProbe(pool),
		{Name: "event bus", Check: func(ctx context.Context) (string, bool, error) {
			info, err := js.AccountInfo(ctx)
			if err != nil {
				return "", false, err
			}
			return fmt.Sprintf("%d streams, %d consumers", info.Streams, info.Consumers), false, nil
		}},
		admin.OutboxProbe(pool),
		admin.DeadLetterProbe(pool),
		{Name: "search", Check: func(ctx context.Context) (string, bool, error) {
			st, err := searchClient.Health(ctx)
			if err != nil {
				return "", false, err
			}
			// A single-node cluster is yellow (no replica copies) and fine.
			return "cluster " + st, st == "red", nil
		}},
		{Name: "object storage", Check: func(ctx context.Context) (string, bool, error) {
			return "bucket " + cfg.UploadBucket, false, objects.Ping(ctx, cfg.UploadBucket)
		}},
	})
	if err != nil {
		return err
	}
	closures := &erasure.Service{Pool: pool, Deps: erasure.Deps{Photos: storage.Bucket{Store: objects, Name: cfg.MediaBucket}}}
	var directory identity.Directory
	if cfg.DirectoryURL != "" {
		secret, err := identity.ReadSecret(cfg.DirectorySecretFile)
		if err != nil {
			return fmt.Errorf("directory secret: %w", err)
		}
		kc := identity.NewKeycloak(identity.KeycloakConfig{URL: cfg.DirectoryURL, Realm: cfg.DirectoryRealm, ClientID: cfg.DirectoryClientID, ClientSecret: secret})
		directory, closures.Deps.Accounts = kc, kc
	}
	if err := startEmailNotices(ctx, cfg, pool, js, directory); err != nil {
		return err
	}
	if err := startPushNotices(ctx, cfg, pool, js, audience); err != nil {
		return err
	}
	phoneSignup, err := phoneSignupHandler(ctx, cfg, pool, directory, rdb)
	if err != nil {
		return err
	}
	payProvider, err := paymentProvider(cfg)
	if err != nil {
		return err
	}
	market := shop.New(pool, stepUp, storage.Bucket{Store: objects, Name: cfg.MediaBucket}, append(paymentsFor(payProvider), shop.WithPinTargets(pinTargets(videos, streams)))...)
	play, err := playBilling(cfg)
	if err != nil {
		return err
	}
	coinSales := coinsService(pool, cfg, stepUp, streams, payProvider, market, play, soc, directory)
	if play != nil {
		go syncPlayVoided(ctx, coinSales)
	}
	go eraseAccounts(ctx, closures)
	handler, err := api.NewRouter(api.RouterDeps{
		MediaBaseURL: cfg.MediaBaseURL,
		Services: api.Services{
			Users:    people,
			Closures: closures,
			Content:  videos,
			Feed: feed.New(videos, feed.Deps{Ads: adServer, Reports: standingCache,
				Ranking: feedRanking(cfg, soc, stats, people)}),
			Social:        soc,
			Moderation:    moderation.New(pool, videos, people, soc, stepUp, standingCache),
			Notifications: notes,
			Messages:      messages.New(pool, people, soc, filter, messages.WithNotifier(notifier), messages.WithSettings(settings)),
			Events:        hub,
			Rules:         rules.NewAdmin(filter, stepUp),
			Logs:          logs,
			Health:        healthChecker,
			DeadLetters:   deadLetters,
			Roles:         identity.New(pool, directory, stepUp),
			Search:        finder,
			Payments:      payments.New(pool, stepUp),
			Coins:         coinSales,
			Shop:          market,
			Integrations:  integrations.New(pool),
			Audit:         audit.Trail{Pool: pool, StepUp: stepUp},
			Helpdesk:      helpdesk.New(pool, stepUp),
			Ads:           ads.New(pool, videos, people, stepUp, ads.WithAlcoholBlockedCountries(cfg.AdsAlcoholBlockedCountries)),
			Live:          streams,
			Analytics:     stats,
		},
		Verifier:        verifier,
		Standing:        standingCache.Lookup,
		Closed:          closures.Closed,
		Idempotency:     &httpx.PGIdempotencyStore{Pool: pool},
		RateLimiter:     &httpx.RedisRateLimiter{Client: rdb, Limit: cfg.RateLimit, Window: cfg.RateWindow, Prefix: "rl:core-api:"},
		Docs:            apidocs.Policy{Roles: []string{authz.RoleStaff, authz.RoleAdmin}, ACR: cfg.StepUpACR},
		CORS:            httpx.NewCORS(cfg.CORSOrigins),
		Ready:           pool.Ping,
		Observe:         func(h http.Handler) http.Handler { return telemetry.TraceMiddleware(metrics.Middleware(h)) },
		PaymentWebhooks: coins.WebhookHandler(coinSales, payProvider),
		PhoneSignup:     phoneSignup,
		VideoStart:      metrics.ObserveVideoStart,
	})
	if err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    32 << 10,
	}
	// Metrics on their own listener: scraped on the private network, never
	// routed by the gateway.
	metricsMux := http.NewServeMux()
	metricsMux.Handle("/metrics", metrics.Handler())
	// The media server's admission webhook (signed; ADR 0020).
	metricsMux.Handle("/internal/live/admission", live.AdmissionHandler(streams, liveSecret))
	metricsSrv := &http.Server{Addr: cfg.MetricsAddr, Handler: metricsMux, ReadHeaderTimeout: 5 * time.Second}

	errc := make(chan error, 2)
	go func() {
		slog.Info("core-api listening", "addr", cfg.HTTPAddr)
		errc <- srv.ListenAndServe()
	}()
	go func() {
		slog.Info("metrics listening", "addr", cfg.MetricsAddr)
		errc <- metricsSrv.ListenAndServe()
	}()
	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	_ = metricsSrv.Shutdown(shutdown)
	return srv.Shutdown(shutdown)
}

// eraseAccounts erases accounts deleted 30 days ago, once an hour (ADR 0066).
func eraseAccounts(ctx context.Context, closures *erasure.Service) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		n, err := closures.Run(ctx, time.Now())
		if err != nil {
			slog.Error("erasing accounts failed; trying again in an hour", "err", err)
		}
		if n > 0 {
			slog.Info("deleted accounts erased", "accounts", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// friends says whether a and b follow each other (ADR 0045).
func friends(ctx context.Context, soc social.Service, a, b uuid.UUID) (bool, error) {
	ab, err := soc.Follows(ctx, a, b)
	if err != nil || !ab {
		return false, err
	}
	return soc.Follows(ctx, b, a)
}

// publishScheduled publishes scheduled posts once a minute (ADR 0045).
func publishScheduled(ctx context.Context, pool *pgxpool.Pool) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		if n, err := content.PublishDue(ctx, pool, time.Now()); err != nil {
			slog.Error("scheduled posts publish failed", "err", err)
		} else if n > 0 {
			slog.Info("scheduled posts published", "videos", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// endDroppedLive ends LIVE streams whose encoder did not come back within
// the reconnect grace (ADR 0048).
func endDroppedLive(ctx context.Context, pool *pgxpool.Pool) {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		if n, err := live.EndDropped(ctx, pool, time.Now(), live.ReconnectGrace); err != nil {
			slog.Error("ending dropped LIVE streams failed", "err", err)
		} else if n > 0 {
			slog.Info("dropped LIVE streams ended", "streams", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// newAccountHold is the new-account hold (ADR 0015); maxAge 0 turns it off.
func newAccountHold(pool *pgxpool.Pool, maxAge time.Duration) *content.Hold {
	if maxAge <= 0 {
		return nil
	}
	return &content.Hold{MaxAge: maxAge, First: content.DefaultHoldFirst, AccountCreated: func(ctx context.Context, id uuid.UUID) (time.Time, error) {
		return users.CreatedAt(ctx, pool, id)
	}}
}

// purgeExpired deletes data past its retention once an hour: raw views,
// rule hits, notifications and ad impressions. It also settles campaigns
// past their last day (ad revenue, unspent budget back to the advertiser).
func purgeExpired(ctx context.Context, pool *pgxpool.Pool, stats analytics.Service, filter *rules.Engine, adServer ads.Server) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		if n, err := stats.Purge(ctx, time.Now()); err != nil {
			slog.Error("analytics purge failed", "err", err)
		} else if n > 0 {
			slog.Info("analytics views purged", "rows", n)
		}
		if n, err := filter.Purge(ctx); err != nil {
			slog.Error("rule hits purge failed", "err", err)
		} else if n > 0 {
			slog.Info("rule hits purged", "rows", n)
		}
		if n, err := users.PurgeScreenTime(ctx, pool, time.Now()); err != nil {
			slog.Error("screen time purge failed", "err", err)
		} else if n > 0 {
			slog.Info("screen time purged", "days", n)
		}
		if n, err := social.PurgeComments(ctx, pool, time.Now()); err != nil {
			slog.Error("deleted comments purge failed", "err", err)
		} else if n > 0 {
			slog.Info("deleted comments purged", "rows", n)
		}
		if n, err := content.PurgeDeleted(ctx, pool, time.Now()); err != nil {
			slog.Error("deleted videos purge failed", "err", err)
		} else if n > 0 {
			slog.Info("deleted videos purged", "videos", n)
		}
		if n, err := notifications.Purge(ctx, pool, time.Now()); err != nil {
			slog.Error("notifications purge failed", "err", err)
		} else if n > 0 {
			slog.Info("notifications purged", "rows", n)
		}
		if n, err := ads.SettleEnded(ctx, pool, time.Now()); err != nil {
			slog.Error("ended campaigns settle failed", "err", err)
		} else if n > 0 {
			slog.Info("ended campaigns settled", "campaigns", n)
		}
		if n, err := coins.ReleaseEarnings(ctx, pool, time.Now()); err != nil {
			slog.Error("gift earnings release failed", "err", err)
		} else if n > 0 {
			slog.Info("gift earnings released", "creators", n)
		}
		if n, err := shop.ExpireUnpaid(ctx, pool, time.Now()); err != nil {
			slog.Error("unpaid orders expiry failed", "err", err)
		} else if n > 0 {
			slog.Info("unpaid orders cancelled", "orders", n)
		}
		if n, err := shop.AutoDeliver(ctx, pool, time.Now()); err != nil {
			slog.Error("order auto-delivery failed", "err", err)
		} else if n > 0 {
			slog.Info("orders marked delivered", "orders", n)
		}
		if n, err := shop.Settle(ctx, pool, time.Now()); err != nil {
			slog.Error("shop settlement failed", "err", err)
		} else if n > 0 {
			slog.Info("shop orders settled", "orders", n)
		}
		if n, err := adServer.PurgeImpressions(ctx, time.Now()); err != nil {
			slog.Error("ad impressions purge failed", "err", err)
		} else if n > 0 {
			slog.Info("ad impressions purged", "rows", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// paymentProvider is the provider for coin packs and Shop orders
// (ADR 0034, 0038, 0051). Chapa takes ETB cards and mobile money when its
// key is configured; otherwise the fake provider runs when its webhook
// secret is configured; with no provider, nothing is on sale.
func paymentProvider(cfg config.CoreAPI) (coins.Provider, error) {
	if cfg.ChapaSecretKeyFile != "" {
		key, err := secrets.ReadFile(cfg.ChapaSecretKeyFile)
		if err != nil {
			return nil, fmt.Errorf("chapa secret key: %w", err)
		}
		hook, err := secrets.ReadFile(cfg.ChapaWebhookSecretFile)
		if err != nil {
			return nil, fmt.Errorf("chapa webhook secret: %w", err)
		}
		if cfg.ChapaCallbackURL == "" || cfg.ChapaReturnURL == "" {
			return nil, errors.New("chapa: LOOP_CHAPA_CALLBACK_URL and LOOP_CHAPA_RETURN_URL are required")
		}
		return &coins.ChapaProvider{SecretKey: key, WebhookSecret: []byte(hook), BaseURL: cfg.ChapaBaseURL,
			CallbackURL: cfg.ChapaCallbackURL, ReturnURL: cfg.ChapaReturnURL}, nil
	}
	if cfg.PaymentsFakeSecretFile == "" {
		return nil, nil
	}
	s, err := secrets.ReadFile(cfg.PaymentsFakeSecretFile)
	if err != nil {
		return nil, fmt.Errorf("fake payments secret: %w", err)
	}
	slog.Warn("payments: the FAKE payment provider is on; no real money is taken")
	return coins.FakeProvider{Secret: []byte(s), CheckoutURL: cfg.PaymentsFakeCheckoutURL}, nil
}

// phoneSignupHandler serves phone sign-up (ADR 0052) when the staff
// directory can create accounts and an SMS sender is configured.
func phoneSignupHandler(ctx context.Context, cfg config.CoreAPI, pool *pgxpool.Pool, directory identity.Directory, rdb *redis.Client) (http.Handler, error) {
	accounts, ok := directory.(identity.PhoneAccounts)
	if !ok {
		return nil, nil
	}
	var sms identity.SMSSender
	fixed := ""
	switch {
	case cfg.AfroMessageTokenFile != "":
		tok, err := secrets.ReadFile(cfg.AfroMessageTokenFile)
		if err != nil {
			return nil, fmt.Errorf("afromessage token: %w", err)
		}
		sms = identity.AfroMessage{Token: tok, IdentifierID: cfg.AfroMessageIdentifierID, SenderName: cfg.AfroMessageSender}
	case cfg.SMSFake:
		slog.Warn("sms: the FAKE sender is on; sign-up codes are only logged")
		sms = &identity.FakeSMS{}
		if c := cfg.SMSFakeCode; len(c) == 6 && strings.Trim(c, "0123456789") == "" {
			slog.Warn("sms: every sign-up code is the fixed fake code")
			fixed = c
		}
	default:
		return nil, nil
	}
	svc := identity.NewPhoneSignup(pool, identity.PhoneSignupConfig{SMS: sms, Accounts: accounts, Prefixes: cfg.PhoneSignupPrefixes, FixedCode: fixed,
		IPLimiter: &httpx.RedisRateLimiter{Client: rdb, Limit: 20, Window: time.Hour, Prefix: "rl:signup:"}})
	go func() {
		t := time.NewTicker(time.Hour)
		defer t.Stop()
		for {
			if _, err := svc.Purge(ctx, time.Now()); err != nil {
				slog.Error("phone codes purge failed", "err", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
	return svc.Handler(), nil
}

// syncPlayVoided reverses refunded and charged back Play purchases hourly.
func syncPlayVoided(ctx context.Context, svc coins.Service) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		if n, err := svc.SyncPlayVoided(ctx); err != nil {
			slog.Error("play voided purchases sync failed", "err", err)
		} else if n > 0 {
			slog.Info("play purchases reversed", "purchases", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// playBilling is Google Play Billing for Android coin packs (ADR 0051),
// on when the app's package and a service account key are configured.
func playBilling(cfg config.CoreAPI) (coins.PlayAPI, error) {
	if cfg.PlayPackage == "" {
		return nil, nil
	}
	key, err := secrets.ReadFile(cfg.PlayServiceAccountFile)
	if err != nil {
		return nil, fmt.Errorf("play service account: %w", err)
	}
	return &coins.PlayClient{Package: cfg.PlayPackage, ServiceAccountJSON: []byte(key)}, nil
}

// paymentsFor gives the Shop the payment provider, if there is one.
func paymentsFor(p coins.Provider) []shop.Option {
	if p == nil {
		return nil
	}
	return []shop.Option{shop.WithPayments(shop.CoinsProvider{P: p})}
}

// coinsService wires the coins module (ADR 0034). Webhooks that are not
// about coin packs go to the Shop.
func coinsService(pool *pgxpool.Pool, cfg config.CoreAPI, stepUp authz.StepUpPolicy, streams live.Service, provider coins.Provider, market shop.Service, play coins.PlayAPI, soc social.Service, directory identity.Directory) coins.Service {
	opts := []coins.Option{coins.WithStreams(streams), coins.WithEarningsHold(cfg.GiftEarningsHold), coins.WithPlay(play),
		coins.WithOtherCheckouts(shop.CoinsWebhooks(market)),
		coins.WithNewAccountLimit(cfg.CoinsNewAccountAge, cfg.CoinsNewAccountDailyCoins, func(ctx context.Context, id uuid.UUID) (time.Time, error) {
			return users.CreatedAt(ctx, pool, id)
		})}
	// Gifts for comments need the receiver's age, which only Keycloak knows.
	if ages, ok := directory.(identity.BirthDates); ok {
		opts = append(opts, coins.WithCommentGifts(commentGifting(soc, ages)))
	}
	return coins.New(pool, stepUp, provider, opts...)
}

// commentGifting connects comment gifts to comments and birth dates (ADR 0060).
func commentGifting(soc social.Service, ages identity.BirthDates) coins.CommentGifting {
	return coins.CommentGifting{
		Comment: func(ctx context.Context, id uuid.UUID) (coins.GiftedComment, error) {
			c, v, err := soc.Comment(ctx, id)
			return coins.GiftedComment{AuthorID: c.AuthorID, VideoID: c.VideoID, VideoCreatorID: v.CreatorID}, err
		},
		Age: func(ctx context.Context, user uuid.UUID) (int, bool, error) {
			born, err := ages.BirthDate(ctx, user)
			if err != nil || born == nil {
				return 0, false, err
			}
			return authz.YearsOld(*born, time.Now()), true, nil
		},
	}
}

// liveService wires the live module. LIVE is optional: without an ingest
// URL and webhook secret, creating streams is refused.
func liveService(pool *pgxpool.Pool, cfg config.CoreAPI, stepUp authz.StepUpPolicy, deps live.Deps) (live.Service, []byte, error) {
	var secret []byte
	if cfg.LiveWebhookSecretFile != "" {
		s, err := secrets.ReadFile(cfg.LiveWebhookSecretFile)
		if err != nil {
			return nil, nil, err
		}
		secret = []byte(s)
	}
	var ingest live.Disconnector
	if cfg.LiveAPIURL != "" && cfg.LiveAPITokenFile != "" {
		token, err := secrets.ReadFile(cfg.LiveAPITokenFile)
		if err != nil {
			return nil, nil, err
		}
		ingest = &live.OMEClient{BaseURL: cfg.LiveAPIURL, Token: token}
	}
	ingestURL := cfg.LiveIngestURL
	if len(secret) == 0 {
		ingestURL = "" // nothing could ever be admitted
	}
	// Playback tickets are signed with a key derived from the webhook
	// secret, which only core-api and the media server hold.
	var ticketKey []byte
	if len(secret) > 0 {
		m := hmac.New(sha256.New, secret)
		m.Write([]byte("loop live playback tickets v1"))
		ticketKey = m.Sum(nil)
	}
	lc := live.Config{IngestURL: ingestURL, PlaybackURL: cfg.LivePlaybackURL, MinAge: live.DefaultMinAge,
		MinAccountAge: cfg.LiveMinAccountAge, TicketKey: ticketKey}
	return live.New(pool, lc, ingest, stepUp, deps), secret, nil
}

// healthcheck asks the local server for /readyz. Exit 0 when ready.
func healthcheck() int {
	addr := os.Getenv("LOOP_HTTP_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	// Only the port is taken from the setting; the probe always goes to
	// this container's loopback address.
	_, portText, err := net.SplitHostPort(addr)
	if err != nil {
		return 1
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return 1
	}
	u := url.URL{Scheme: "http", Host: net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), Path: "/readyz"}
	c := &http.Client{Timeout: 2 * time.Second}
	resp, err := c.Get(u.String())
	if err != nil {
		return 1
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		return 1
	}
	return 0
}

func auditVerify() int {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	dsn, err := secrets.ReadFile(os.Getenv("LOOP_DB_DSN_FILE"))
	if err != nil {
		slog.Error("audit-verify", "err", err)
		return 2
	}
	pool, err := db.Open(ctx, dsn)
	if err != nil {
		slog.Error("audit-verify", "err", err)
		return 2
	}
	defer pool.Close()
	rep, err := audit.Verify(ctx, pool)
	if err != nil {
		slog.Error("audit-verify", "err", err)
		return 2
	}
	if !rep.Intact {
		slog.Error("audit chain broken", "rows", rep.Rows, "broken_at", rep.BrokenAt, "reason", rep.Reason)
		return 1
	}
	slog.Info("audit chain intact", "rows", rep.Rows, "head", fmt.Sprintf("%x", rep.Head))
	return 0
}

// healthChecks are the platform checks exported as metrics; the alert
// rules in infra/observability fire on them (see docs/runbooks).
func healthChecks(pool *pgxpool.Pool) []telemetry.Check {
	return []telemetry.Check{
		{
			Name: "audit_chain_intact", Every: 5 * time.Minute,
			Help: "1 when the audit log's hash chain verified on the last run, 0 when it is broken.",
			Run: func(ctx context.Context) (float64, error) {
				rep, err := audit.Verify(ctx, pool)
				if err != nil {
					return 0, err
				}
				if !rep.Intact {
					slog.Error("audit chain broken", "broken_at", rep.BrokenAt, "reason", rep.Reason)
					return 0, nil
				}
				return 1, nil
			},
		},
		{
			Name: "ledger_unbalanced_entries", Every: time.Minute,
			Help: "Journal entries whose postings do not sum to zero per currency (must be 0).",
			Run: func(ctx context.Context) (float64, error) {
				var n int64
				err := pool.QueryRow(ctx, `SELECT count(*) FROM (SELECT journal_entry_id FROM payments.postings
					GROUP BY journal_entry_id, currency HAVING sum(amount_minor) <> 0) x`).Scan(&n)
				return float64(n), err
			},
		},
		{
			Name: "outbox_oldest_unsent_age_seconds", Every: 30 * time.Second,
			Help: "Age of the oldest outbox row not yet published (0 when none).",
			Run: func(ctx context.Context) (float64, error) {
				var age float64
				err := pool.QueryRow(ctx, `SELECT coalesce(extract(epoch FROM now() - min(created_at)), 0)
					FROM platform.outbox WHERE sent_at IS NULL`).Scan(&age)
				return age, err
			},
		},
	}
}

func searchReindex() int {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	dsn, err := secrets.ReadFile(os.Getenv("LOOP_DB_DSN_FILE"))
	if err != nil {
		slog.Error("search-reindex", "err", err)
		return 2
	}
	pool, err := db.Open(ctx, dsn)
	if err != nil {
		slog.Error("search-reindex", "err", err)
		return 2
	}
	defer pool.Close()
	people, err := users.ReplayCreated(ctx, pool)
	if err != nil {
		slog.Error("search-reindex", "err", err)
		return 1
	}
	videos, err := content.ReplayPublished(ctx, pool)
	if err != nil {
		slog.Error("search-reindex", "err", err)
		return 1
	}
	slog.Info("search-reindex queued", "users", people, "videos", videos)
	return 0
}

// startEmailNotices runs the "email-notices" consumer when an SMTP relay and
// the directory (for addresses) are configured (ADR 0030).
func startEmailNotices(ctx context.Context, cfg config.CoreAPI, pool *pgxpool.Pool, js jetstream.JetStream, directory identity.Directory) error {
	if cfg.SMTPAddr == "" {
		return nil
	}
	if directory == nil {
		slog.Warn("email notices off: LOOP_SMTP_ADDR is set but the directory (LOOP_KEYCLOAK_ADMIN_URL) is not")
		return nil
	}
	mc := mail.Config{Addr: cfg.SMTPAddr, User: cfg.SMTPUser, From: cfg.SMTPFrom, CAFile: cfg.SMTPCAFile}
	if cfg.SMTPUser != "" {
		pw, err := secrets.ReadFile(cfg.SMTPPasswordFile)
		if err != nil {
			return fmt.Errorf("smtp password: %w", err)
		}
		mc.Password = pw
	}
	sender, err := mail.New(mc)
	if err != nil {
		return err
	}
	emailer := notifications.NewEmailer(pool, directoryAddresses{directory}, sender)
	go func() {
		if err := events.ConsumeWith(ctx, js, "email-notices", notifications.EmailSubjects, emailer.Handle, events.Options{NewOnly: true}); err != nil && !errors.Is(err, events.ErrStopped) {
			slog.Error("email notices consumer stopped", "err", err)
		}
	}()
	return nil
}

// directoryAddresses reads email addresses from Keycloak.
type directoryAddresses struct{ d identity.Directory }

func (a directoryAddresses) Email(ctx context.Context, id uuid.UUID) (string, error) {
	u, err := a.d.User(ctx, id)
	var p *httpx.Problem
	if errors.As(err, &p) && p.Status == http.StatusNotFound {
		return "", notifications.ErrNoAddress
	}
	if err != nil {
		return "", err
	}
	if u.Email == "" {
		return "", notifications.ErrNoAddress
	}
	return u.Email, nil
}

// startPushNotices runs the "push-notices" consumer when FCM credentials
// are configured (ADR 0031).
func startPushNotices(ctx context.Context, cfg config.CoreAPI, pool *pgxpool.Pool, js jetstream.JetStream, audience notifications.Audience) error {
	if cfg.FCMCredentialsFile == "" {
		return nil
	}
	sender, err := push.New(push.Config{CredentialsFile: cfg.FCMCredentialsFile, BaseURL: cfg.FCMURL})
	if err != nil {
		return err
	}
	pusher := notifications.NewPusher(pool, sender).WithAudience(audience)
	go func() {
		if err := events.ConsumeWith(ctx, js, "push-notices", notifications.PushSubjects, pusher.Handle, events.Options{NewOnly: true}); err != nil && !errors.Is(err, events.ErrStopped) {
			slog.Error("push notices consumer stopped", "err", err)
		}
	}()
	return nil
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

// feedRanking is the For You ranking (ADR 0056); LOOP_FEED_RANKING=off
// serves newest first instead.
func feedRanking(cfg config.CoreAPI, soc social.Service, stats analytics.Service, people users.Service) *feed.Ranking {
	if cfg.FeedRankingOff {
		slog.Warn("For You ranking is off (LOOP_FEED_RANKING=off): the feed is newest first")
		return nil
	}
	// ShareFor stays 0 so a post shows in the next scroll at once; raise it
	// if the candidate queries become a load problem (ADR 0056).
	return &feed.Ranking{Social: soc, Views: stats, Prefs: feed.UserPrefs(people)}
}

// finishBattles ends LIVE battles whose time is up and expires unanswered
// invites (ADR 0058).
func finishBattles(ctx context.Context, streams live.Service) {
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for {
		if n, err := streams.FinishBattles(ctx, time.Now()); err != nil {
			slog.Error("finishing LIVE battles failed", "err", err)
		} else if n > 0 {
			slog.Info("LIVE battles finished", "battles", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
