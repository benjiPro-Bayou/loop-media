// Package config loads non-secret settings from the environment. Values
// that are secret are given as file paths and read through package secrets.
package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// CoreAPI is core-api's configuration.
type CoreAPI struct {
	HTTPAddr        string
	DBDSNFile       string
	OIDCIssuer      string
	OIDCAudience    string
	OIDCJWKSURL     string
	S3Endpoint      string
	S3Secure        bool
	S3AccessKeyFile string
	S3SecretKeyFile string
	UploadBucket    string
	UploadMaxBytes  int64
	UploadURLTTL    time.Duration
	StepUpACR       string
	StepUpMaxAge    time.Duration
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
	c := CoreAPI{
		HTTPAddr:        envOr("LOOP_HTTP_ADDR", ":8080"),
		DBDSNFile:       req("LOOP_DB_DSN_FILE"),
		OIDCIssuer:      req("LOOP_OIDC_ISSUER"),
		OIDCAudience:    envOr("LOOP_OIDC_AUDIENCE", "core-api"),
		OIDCJWKSURL:     req("LOOP_OIDC_JWKS_URL"),
		S3Endpoint:      req("LOOP_S3_ENDPOINT"),
		S3Secure:        envOr("LOOP_S3_SECURE", "true") == "true",
		S3AccessKeyFile: req("LOOP_S3_ACCESS_KEY_FILE"),
		S3SecretKeyFile: req("LOOP_S3_SECRET_KEY_FILE"),
		UploadBucket:    envOr("LOOP_UPLOAD_BUCKET", "quarantine"),
		StepUpACR:       envOr("LOOP_STEPUP_ACR", "mfa"),
	}
	var err error
	if c.UploadMaxBytes, err = strconv.ParseInt(envOr("LOOP_UPLOAD_MAX_BYTES", "2147483648"), 10, 64); err != nil {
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
