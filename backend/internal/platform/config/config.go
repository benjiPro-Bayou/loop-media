// Package config loads non-secret settings from the environment. Values
// that are secret are given as file paths and read through package secrets.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// CoreAPI is core-api's configuration.
type CoreAPI struct {
	HTTPAddr        string
	MetricsAddr     string // Prometheus /metrics, private network only
	DBDSNFile       string
	OIDCIssuer      string
	OIDCAudience    string
	OIDCJWKSURL     string
	S3Endpoint      string
	S3Secure        bool
	S3PublicURL     string // e.g. http://localhost:9000; empty = S3Endpoint
	S3Region        string
	S3AccessKeyFile string
	S3SecretKeyFile string
	UploadBucket    string
	// MediaBucket holds public media; core-api writes product photos there.
	MediaBucket    string
	UploadMaxBytes int64
	UploadURLTTL   time.Duration
	// NewAccountHold is how young an account must be for its first
	// videos to wait for review (0 turns the hold off).
	NewAccountHold time.Duration
	// AdsAlcoholBlockedCountries: ISO 3166-1 alpha-2 codes where alcohol
	// campaigns are refused (LOOP_ADS_ALCOHOL_BLOCKED_COUNTRIES, comma
	// separated; the list legal confirms, ADR 0033).
	AdsAlcoholBlockedCountries []string
	StepUpACR                  string
	StepUpMaxAge               time.Duration
	RedisAddr                  string
	RedisUser                  string
	RedisPassFile              string
	RedisCAFile                string // PEM CA for Redis TLS; empty = system roots
	NATSURL                    string // e.g. tls://nats:4222
	NATSUser                   string
	NATSPassFile               string
	NATSCAFile                 string // PEM CA for NATS TLS; empty = system roots
	SearchURL                  string // OpenSearch, e.g. https://opensearch:9200
	SearchUser                 string // empty = no authentication (development only)
	SearchPassFile             string
	SearchCAFile               string
	MediaBaseURL               string // public URL of the media bucket (ADR 0015); empty = no playback URLs
	RateLimit                  int
	RateWindow                 time.Duration
	CORSOrigins                []string
	// LIVE (ADR 0020). Without LiveIngestURL and LiveWebhookSecretFile,
	// creating a stream is refused and the admission webhook refuses all.
	LiveIngestURL   string // shown to encoders, e.g. rtmp://live.loop.example:1935/app
	LivePlaybackURL string // LL-HLS base, e.g. https://live.loop.example
	LokiURL         string // Loki HTTP API for the admin Logs screen; empty turns it off
	LokiCAFile      string
	LokiTenant      string
	// PrometheusURL is Prometheus's HTTP API for the admin Overview's
	// incidents and scrape targets (ADR 0043); empty leaves them out.
	PrometheusURL    string
	PrometheusCAFile string
	// Roles & access (ADR 0026): Keycloak admin API through a service
	// account. An empty DirectoryURL turns the Roles screen off.
	DirectoryURL          string // Keycloak base URL, e.g. http://keycloak:8080/auth
	DirectoryRealm        string
	DirectoryClientID     string
	DirectorySecretFile   string
	LiveWebhookSecretFile string // shared with the media server's AdmissionWebhooks
	// Coin payments (ADR 0034). PaymentsFakeSecretFile turns on the fake
	// provider (development, CI, test builds); without a provider coins
	// are not on sale.
	PaymentsFakeSecretFile  string
	PaymentsFakeCheckoutURL string // the fake provider's checkout page (cmd/dev-pay)
	// Chapa (ADR 0051): ETB cards and mobile money for web coin packs and
	// Shop orders. Takes over from the fake provider when its key is set.
	ChapaSecretKeyFile     string
	ChapaWebhookSecretFile string
	ChapaBaseURL           string
	ChapaCallbackURL       string // Loop's public /webhooks/payments/chapa URL
	ChapaReturnURL         string // where payers land after paying
	// Phone sign-up by SMS (ADR 0052): AfroMessage when its token file is
	// set, else the fake sender when SMSFake is true; off otherwise.
	AfroMessageTokenFile    string
	AfroMessageIdentifierID string
	AfroMessageSender       string
	SMSFake                 bool
	// SMSFakeCode, with SMSFake, makes every sign-up code this value so
	// testers can sign up without reading logs. Ignored without SMSFake.
	SMSFakeCode string
	// FeedRankingOff turns the For You ranking off (ADR 0056): the feed
	// falls back to newest first. A kill switch for ops.
	FeedRankingOff      bool
	PhoneSignupPrefixes []string
	// Google Play Billing for coin packs on Android (ADR 0051).
	PlayPackage            string
	PlayServiceAccountFile string
	// GiftEarningsHold: how long creators' gift earnings wait before they
	// can be paid out (ADR 0035, default 7 days).
	GiftEarningsHold time.Duration
	// CoinsNewAccountAge and CoinsNewAccountDailyCoins: accounts younger
	// than the age may buy at most that many coins per 24 hours (ADR 0036).
	CoinsNewAccountAge        time.Duration
	CoinsNewAccountDailyCoins int64
	LiveAPIURL                string // media server REST API, e.g. http://ome:8081 (moderator stop)
	LiveAPITokenFile          string
	// LiveMinAccountAge: how old an account must be to go LIVE (default 30
	// days; 0 in the development stack so the seeded creator can stream).
	LiveMinAccountAge time.Duration
	// Email notices (ADR 0030): SMTP relay with STARTTLS. An empty SMTPAddr
	// turns email off; email also needs the directory (DirectoryURL) to
	// find addresses.
	SMTPAddr         string // host:port, e.g. smtp.example.internal:587
	SMTPUser         string
	SMTPPasswordFile string
	SMTPFrom         string // e.g. Loop <no-reply@loop.example>
	SMTPCAFile       string // PEM CA for the relay; empty = system roots
	// Push (ADR 0031): Firebase Cloud Messaging HTTP v1 with a Google
	// service-account file from Vault. An empty file turns push off.
	FCMCredentialsFile string
	FCMURL             string // default https://fcm.googleapis.com
}

// LoadCoreAPI reads LOOP_* variables. Required values without a safe
// default return an error.
func LoadCoreAPI() (CoreAPI, error) {
	var errs []string
	req := func(k string) string {
		v := os.Getenv(k)
		if v == "" {
			errs = append(errs, k)
		}
		return v
	}
	var err error
	c := CoreAPI{
		HTTPAddr:        envOr("LOOP_HTTP_ADDR", ":8080"),
		MetricsAddr:     envOr("LOOP_METRICS_ADDR", ":9090"),
		DBDSNFile:       req("LOOP_DB_DSN_FILE"),
		OIDCIssuer:      req("LOOP_OIDC_ISSUER"),
		OIDCAudience:    envOr("LOOP_OIDC_AUDIENCE", "core-api"),
		OIDCJWKSURL:     req("LOOP_OIDC_JWKS_URL"),
		S3Endpoint:      req("LOOP_S3_ENDPOINT"),
		S3Secure:        envOr("LOOP_S3_SECURE", "true") == "true",
		S3PublicURL:     os.Getenv("LOOP_S3_PUBLIC_URL"),
		S3Region:        envOr("LOOP_S3_REGION", "us-east-1"),
		S3AccessKeyFile: req("LOOP_S3_ACCESS_KEY_FILE"),
		S3SecretKeyFile: req("LOOP_S3_SECRET_KEY_FILE"),
		UploadBucket:    envOr("LOOP_UPLOAD_BUCKET", "quarantine"),
		MediaBucket:     envOr("LOOP_MEDIA_BUCKET", "media"),
		StepUpACR:       envOr("LOOP_STEPUP_ACR", "mfa"),
		RedisAddr:       req("LOOP_REDIS_ADDR"),
		RedisUser:       envOr("LOOP_REDIS_USER", "core-api"),
		RedisPassFile:   req("LOOP_REDIS_PASSWORD_FILE"),
		RedisCAFile:     os.Getenv("LOOP_REDIS_CA_FILE"),
		NATSURL:         req("LOOP_NATS_URL"),
		NATSUser:        envOr("LOOP_NATS_USER", "core-api"),
		NATSPassFile:    req("LOOP_NATS_PASSWORD_FILE"),
		NATSCAFile:      os.Getenv("LOOP_NATS_CA_FILE"),
		SearchURL:       req("LOOP_SEARCH_URL"),
		SearchUser:      os.Getenv("LOOP_SEARCH_USER"),
		SearchPassFile:  os.Getenv("LOOP_SEARCH_PASSWORD_FILE"),
		SearchCAFile:    os.Getenv("LOOP_SEARCH_CA_FILE"),
		MediaBaseURL:    os.Getenv("LOOP_MEDIA_PUBLIC_URL"),
		CORSOrigins:     splitList(os.Getenv("LOOP_CORS_ORIGINS")),

		LiveIngestURL:           os.Getenv("LOOP_LIVE_INGEST_URL"),
		LivePlaybackURL:         os.Getenv("LOOP_LIVE_PLAYBACK_URL"),
		LiveWebhookSecretFile:   os.Getenv("LOOP_LIVE_WEBHOOK_SECRET_FILE"),
		PaymentsFakeSecretFile:  os.Getenv("LOOP_PAYMENTS_FAKE_SECRET_FILE"),
		PaymentsFakeCheckoutURL: os.Getenv("LOOP_PAYMENTS_FAKE_CHECKOUT_URL"),
		ChapaSecretKeyFile:      os.Getenv("LOOP_CHAPA_SECRET_KEY_FILE"),
		ChapaWebhookSecretFile:  os.Getenv("LOOP_CHAPA_WEBHOOK_SECRET_FILE"),
		ChapaBaseURL:            os.Getenv("LOOP_CHAPA_BASE_URL"),
		ChapaCallbackURL:        os.Getenv("LOOP_CHAPA_CALLBACK_URL"),
		ChapaReturnURL:          os.Getenv("LOOP_CHAPA_RETURN_URL"),
		PlayPackage:             os.Getenv("LOOP_PLAY_PACKAGE"),
		AfroMessageTokenFile:    os.Getenv("LOOP_AFROMESSAGE_TOKEN_FILE"),
		AfroMessageIdentifierID: os.Getenv("LOOP_AFROMESSAGE_IDENTIFIER_ID"),
		AfroMessageSender:       os.Getenv("LOOP_AFROMESSAGE_SENDER"),
		SMSFake:                 os.Getenv("LOOP_SMS_FAKE") == "true",
		SMSFakeCode:             os.Getenv("LOOP_SMS_FAKE_CODE"),
		FeedRankingOff:          os.Getenv("LOOP_FEED_RANKING") == "off",
		PhoneSignupPrefixes:     splitList(envOr("LOOP_PHONE_SIGNUP_PREFIXES", "+251")),
		PlayServiceAccountFile:  os.Getenv("LOOP_PLAY_SERVICE_ACCOUNT_FILE"),
		LiveAPIURL:              os.Getenv("LOOP_LIVE_API_URL"),
		LiveAPITokenFile:        os.Getenv("LOOP_LIVE_API_TOKEN_FILE"),
		LokiURL:                 os.Getenv("LOOP_LOKI_URL"),
		LokiCAFile:              os.Getenv("LOOP_LOKI_CA_FILE"),
		PrometheusURL:           os.Getenv("LOOP_PROMETHEUS_URL"),
		PrometheusCAFile:        os.Getenv("LOOP_PROMETHEUS_CA_FILE"),
		LokiTenant:              os.Getenv("LOOP_LOKI_TENANT"),
		DirectoryURL:            os.Getenv("LOOP_KEYCLOAK_ADMIN_URL"),
		DirectoryRealm:          envOr("LOOP_KEYCLOAK_REALM", "loop"),
		DirectoryClientID:       envOr("LOOP_DIRECTORY_CLIENT_ID", "core-api-directory"),
		DirectorySecretFile:     os.Getenv("LOOP_DIRECTORY_SECRET_FILE"),
		SMTPAddr:                os.Getenv("LOOP_SMTP_ADDR"),
		SMTPUser:                os.Getenv("LOOP_SMTP_USER"),
		SMTPPasswordFile:        os.Getenv("LOOP_SMTP_PASSWORD_FILE"),
		SMTPFrom:                os.Getenv("LOOP_SMTP_FROM"),
		SMTPCAFile:              os.Getenv("LOOP_SMTP_CA_FILE"),
		FCMCredentialsFile:      os.Getenv("LOOP_FCM_CREDENTIALS_FILE"),
		FCMURL:                  os.Getenv("LOOP_FCM_URL"),
	}
	if c.SMTPAddr != "" && (c.SMTPFrom == "" || (c.SMTPUser != "" && c.SMTPPasswordFile == "")) {
		errs = append(errs, "LOOP_SMTP_FROM and LOOP_SMTP_PASSWORD_FILE (with LOOP_SMTP_ADDR)")
	}
	if c.RateLimit, err = strconv.Atoi(envOr("LOOP_RATE_LIMIT", "300")); err != nil || c.RateLimit < 1 {
		errs = append(errs, "LOOP_RATE_LIMIT")
	}
	if c.RateWindow, err = time.ParseDuration(envOr("LOOP_RATE_WINDOW", "1m")); err != nil {
		errs = append(errs, "LOOP_RATE_WINDOW")
	}
	// 2 GiB is the ceiling in the contract (content.MaxUploadBytes).
	if c.UploadMaxBytes, err = strconv.ParseInt(envOr("LOOP_UPLOAD_MAX_BYTES", "2147483648"), 10, 64); err != nil || c.UploadMaxBytes < 1 || c.UploadMaxBytes > 2<<30 {
		errs = append(errs, "LOOP_UPLOAD_MAX_BYTES")
	}
	if c.LiveMinAccountAge, err = time.ParseDuration(envOr("LOOP_LIVE_MIN_ACCOUNT_AGE", "720h")); err != nil || c.LiveMinAccountAge < 0 {
		errs = append(errs, "LOOP_LIVE_MIN_ACCOUNT_AGE")
	}
	if c.GiftEarningsHold, err = time.ParseDuration(envOr("LOOP_GIFT_EARNINGS_HOLD", "168h")); err != nil || c.GiftEarningsHold < 0 {
		errs = append(errs, "LOOP_GIFT_EARNINGS_HOLD")
	}
	if c.CoinsNewAccountAge, err = time.ParseDuration(envOr("LOOP_COINS_NEW_ACCOUNT_AGE", "720h")); err != nil || c.CoinsNewAccountAge < 0 {
		errs = append(errs, "LOOP_COINS_NEW_ACCOUNT_AGE")
	}
	if c.CoinsNewAccountDailyCoins, err = strconv.ParseInt(envOr("LOOP_COINS_NEW_ACCOUNT_DAILY_COINS", "7000"), 10, 64); err != nil || c.CoinsNewAccountDailyCoins < 1 {
		errs = append(errs, "LOOP_COINS_NEW_ACCOUNT_DAILY_COINS")
	}
	if c.UploadURLTTL, err = time.ParseDuration(envOr("LOOP_UPLOAD_URL_TTL", "15m")); err != nil {
		errs = append(errs, "LOOP_UPLOAD_URL_TTL")
	}
	if c.NewAccountHold, err = time.ParseDuration(envOr("LOOP_NEW_ACCOUNT_HOLD", "24h")); err != nil || c.NewAccountHold < 0 {
		errs = append(errs, "LOOP_NEW_ACCOUNT_HOLD")
	}
	for _, code := range strings.Split(os.Getenv("LOOP_ADS_ALCOHOL_BLOCKED_COUNTRIES"), ",") {
		code = strings.TrimSpace(code)
		if code == "" {
			continue
		}
		if len(code) != 2 || strings.ToUpper(code) != code || !isASCIILetters(code) {
			errs = append(errs, "LOOP_ADS_ALCOHOL_BLOCKED_COUNTRIES")
			break
		}
		c.AdsAlcoholBlockedCountries = append(c.AdsAlcoholBlockedCountries, code)
	}
	if c.StepUpMaxAge, err = time.ParseDuration(envOr("LOOP_STEPUP_MAX_AGE", "5m")); err != nil {
		errs = append(errs, "LOOP_STEPUP_MAX_AGE")
	}
	if len(errs) > 0 {
		return c, fmt.Errorf("config: missing or invalid %v", errs)
	}
	return c, nil
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// MediaWorker is media-worker's configuration (ADR 0015).
type MediaWorker struct {
	HealthAddr       string // /healthz, private network only
	NATSURL          string
	NATSUser         string
	NATSPassFile     string
	NATSCAFile       string
	S3Endpoint       string
	S3Secure         bool
	S3Region         string
	S3AccessKeyFile  string
	S3SecretKeyFile  string
	QuarantineBucket string
	MediaBucket      string
	OriginalsBucket  string
	RestrictedBucket string
	ClamdAddr        string
	FFmpegPath       string
	FFprobePath      string
	WorkDir          string
	JobTimeout       time.Duration
	// HashListFile is the child-abuse hash list (ADR 0054); empty skips
	// matching, which production must not do.
	HashListFile string
	// ClassifierURL is the visual classifier (ADR 0057); empty skips it.
	ClassifierURL string
}

// LoadMediaWorker reads MediaWorker from the environment.
func LoadMediaWorker() (MediaWorker, error) {
	var errs []string
	req := func(k string) string {
		v := os.Getenv(k)
		if v == "" {
			errs = append(errs, k)
		}
		return v
	}
	c := MediaWorker{
		HealthAddr:       envOr("LOOP_HEALTH_ADDR", ":8080"),
		NATSURL:          req("LOOP_NATS_URL"),
		NATSUser:         envOr("LOOP_NATS_USER", "media-worker"),
		NATSPassFile:     req("LOOP_NATS_PASSWORD_FILE"),
		NATSCAFile:       os.Getenv("LOOP_NATS_CA_FILE"),
		S3Endpoint:       req("LOOP_S3_ENDPOINT"),
		S3Secure:         envOr("LOOP_S3_SECURE", "true") == "true",
		S3Region:         envOr("LOOP_S3_REGION", "us-east-1"),
		S3AccessKeyFile:  req("LOOP_S3_ACCESS_KEY_FILE"),
		S3SecretKeyFile:  req("LOOP_S3_SECRET_KEY_FILE"),
		QuarantineBucket: envOr("LOOP_QUARANTINE_BUCKET", "quarantine"),
		MediaBucket:      envOr("LOOP_MEDIA_BUCKET", "media"),
		OriginalsBucket:  envOr("LOOP_ORIGINALS_BUCKET", "originals"),
		RestrictedBucket: envOr("LOOP_RESTRICTED_BUCKET", "restricted"),
		ClamdAddr:        req("LOOP_CLAMD_ADDR"),
		FFmpegPath:       envOr("LOOP_FFMPEG", "ffmpeg"),
		FFprobePath:      envOr("LOOP_FFPROBE", "ffprobe"),
		WorkDir:          envOr("LOOP_WORK_DIR", os.TempDir()),
		HashListFile:     os.Getenv("LOOP_HASH_LIST_FILE"),
		ClassifierURL:    os.Getenv("LOOP_CLASSIFIER_URL"),
	}
	var err error
	if c.JobTimeout, err = time.ParseDuration(envOr("LOOP_JOB_TIMEOUT", "30m")); err != nil || c.JobTimeout <= 0 {
		errs = append(errs, "LOOP_JOB_TIMEOUT")
	}
	if len(errs) > 0 {
		return c, fmt.Errorf("config: missing or invalid %v", errs)
	}
	return c, nil
}

func isASCIILetters(s string) bool {
	for _, r := range s {
		if r < 'A' || r > 'Z' {
			return false
		}
	}
	return true
}
