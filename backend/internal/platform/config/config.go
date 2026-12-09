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
	UploadMaxBytes  int64
	UploadURLTTL    time.Duration
	StepUpACR       string
	StepUpMaxAge    time.Duration
	RedisAddr       string
	RedisUser       string
	RedisPassFile   string
	RedisCAFile     string // PEM CA for Redis TLS; empty = system roots
	NATSURL         string // e.g. tls://nats:4222
	NATSUser        string
	NATSPassFile    string
	NATSCAFile      string // PEM CA for NATS TLS; empty = system roots
	SearchURL       string // OpenSearch, e.g. https://opensearch:9200
	SearchUser      string // empty = no authentication (development only)
	SearchPassFile  string
	SearchCAFile    string
	RateLimit       int
	RateWindow      time.Duration
	CORSOrigins     []string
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
		CORSOrigins:     splitList(os.Getenv("LOOP_CORS_ORIGINS")),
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
	if c.UploadURLTTL, err = time.ParseDuration(envOr("LOOP_UPLOAD_URL_TTL", "15m")); err != nil {
		errs = append(errs, "LOOP_UPLOAD_URL_TTL")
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
