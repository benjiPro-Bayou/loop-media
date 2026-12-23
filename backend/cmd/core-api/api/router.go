package api

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	validator "github.com/oapi-codegen/nethttp-middleware"

	"github.com/benjipro-bayou/loop-media/backend/api/openapi"
	"github.com/benjipro-bayou/loop-media/backend/internal/coins"
	"github.com/benjipro-bayou/loop-media/backend/internal/identity"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/apidocs"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/images"
)

// BasePath is where the versioned API is mounted.
const BasePath = "/v1"

// RouterDeps wires the router.
type RouterDeps struct {
	Services Services
	// MediaBaseURL is the public base URL of the media bucket (ADR 0015).
	MediaBaseURL string
	Verifier     authz.Verifier
	// Closed, when set, says whether the caller closed their account; such
	// accounts are refused outside closedAllowed (ADR 0066).
	Closed func(ctx context.Context, user uuid.UUID) (bool, error)
	// Standing, when set, looks up the caller's account standing; suspended
	// and banned accounts are refused outside standingAllowed (ADR 0022).
	Standing    authz.StandingLookup
	Idempotency httpx.IdempotencyStore
	RateLimiter httpx.RateLimiter
	CORS        httpx.CORS
	// Docs says who may read Swagger UI (/docs/) and the versioned
	// OpenAPI file (/openapi/v1.json).
	Docs apidocs.Policy
	// Ready reports whether dependencies (database) are reachable.
	Ready func(context.Context) error
	// Observe, when set, wraps every request (Prometheus metrics).
	Observe func(http.Handler) http.Handler
	// PaymentWebhooks, when set, serves payment provider webhooks at
	// coins.WebhookPath, outside /v1: providers authenticate with a
	// signature, not a Loop token (ADR 0034).
	PaymentWebhooks http.Handler
	// PhoneSignup, when set, serves phone sign-up at identity.PhoneStartPath
	// and identity.PhoneVerifyPath, outside /v1: the caller has no account
	// yet (ADR 0052).
	PhoneSignup http.Handler
	// VideoStart receives app-reported video start times (ADR 0055).
	VideoStart func(time.Duration)
}

// NewRouter builds core-api's HTTP handler.
//
// Every route: request ID, security headers, panic recovery, CORS (so
// preflights are answered before authentication).
// /docs/ and /openapi/v1.json: staff with an MFA login only.
// /v1 adds: JSON-only bodies, authentication, per-user rate limit, OpenAPI
// request validation, idempotency, then the generated strict handler.
func NewRouter(d RouterDeps) (http.Handler, error) {
	spec, err := GetSwagger()
	if err != nil {
		return nil, fmt.Errorf("load embedded spec: %w", err)
	}

	r := chi.NewRouter()
	if d.Observe != nil {
		r.Use(d.Observe)
	}
	r.Use(httpx.RequestIDMiddleware, httpx.SecurityHeadersMiddleware, recoverer, d.CORS.Middleware)
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	r.Get("/readyz", func(w http.ResponseWriter, req *http.Request) {
		if d.Ready != nil {
			if err := d.Ready(req.Context()); err != nil {
				w.Header().Set("Retry-After", "5")
				httpx.WriteProblem(w, req, &httpx.Problem{Type: "about:blank", Title: "Not ready", Status: http.StatusServiceUnavailable})
				return
			}
		}
		w.WriteHeader(http.StatusNoContent)
	})

	if err := apidocs.Mount(r, openapi.CoreAPIv1, d.Verifier, d.Docs); err != nil {
		return nil, err
	}

	if d.PaymentWebhooks != nil {
		r.Handle(coins.WebhookPath, d.PaymentWebhooks)
	}
	if d.PhoneSignup != nil {
		r.Handle(identity.PhoneStartPath, d.PhoneSignup)
		r.Handle(identity.PhoneVerifyPath, d.PhoneSignup)
	}

	strict := NewStrictHandlerWithOptions(&Handlers{S: d.Services, MediaBaseURL: strings.TrimRight(d.MediaBaseURL, "/"), VideoStart: d.VideoStart}, nil, StrictHTTPServerOptions{
		RequestErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			httpx.WriteProblem(w, r, httpx.Validation(err.Error()))
		},
		ResponseErrorHandlerFunc: httpx.WriteProblem,
	})

	r.Route(BasePath, func(v1 chi.Router) {
		v1.Use(
			httpx.JSONBodyMiddleware(httpx.DefaultMaxBodyBytes, photoUploads),
			authz.Middleware(d.Verifier),
			standing(d.Standing),
			closed(d.Closed),
			httpx.RateLimitMiddleware(d.RateLimiter, authz.Scope),
			requestValidator(spec),
			httpx.IdempotencyMiddleware(d.Idempotency, authz.Scope),
		)
		HandlerWithOptions(strict, ChiServerOptions{
			BaseRouter: v1,
			ErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
				httpx.WriteProblem(w, r, httpx.Validation(err.Error()))
			},
		})
	})
	r.NotFound(func(w http.ResponseWriter, req *http.Request) { httpx.WriteProblem(w, req, httpx.NotFound("")) })
	r.MethodNotAllowed(func(w http.ResponseWriter, req *http.Request) {
		httpx.WriteProblem(w, req, &httpx.Problem{Type: "about:blank", Title: "Method Not Allowed", Status: http.StatusMethodNotAllowed})
	})
	return r, nil
}

// photoUploads are the routes that take a binary body: product and profile photos.
var photoUploads = httpx.BinaryRoute{Path: regexp.MustCompile(`^` + BasePath + `/(shop/seller/products/[^/]+/images|users/me/photo)$`),
	Types: []string{"image/*"}, MaxBytes: images.MaxBytes}

func init() {
	// The contract accepts image/*; the server decodes and refuses anything
	// but JPEG and PNG with 400.
	for _, t := range []string{"image/jpeg", "image/png", "image/gif", "image/webp", "image/bmp", "image/tiff", "image/avif", "image/heic", "image/svg+xml"} {
		openapi3filter.RegisterBodyDecoder(t, openapi3filter.FileBodyDecoder)
	}
}

// requestValidator validates every request against the contract and
// renders failures as problem+json. Authentication is done by
// authz.Middleware, so the validator's security check is a no-op.
func requestValidator(spec *openapi3.T) func(http.Handler) http.Handler {
	allowed := allowedMethods(spec)
	return validator.OapiRequestValidatorWithOptions(spec, &validator.Options{
		Prefix:               BasePath,
		DoNotValidateServers: true,
		Options: openapi3filter.Options{
			AuthenticationFunc: openapi3filter.NoopAuthenticationFunc,
			MultiError:         false,
		},
		ErrorHandlerWithOpts: func(_ context.Context, err error, w http.ResponseWriter, r *http.Request, opts validator.ErrorHandlerOpts) {
			switch opts.StatusCode {
			case http.StatusNotFound, http.StatusMethodNotAllowed:
				// The path exists with other methods: 405 with Allow (RFC 9110).
				if methods := allowed(strings.TrimPrefix(r.URL.Path, BasePath)); len(methods) > 0 {
					w.Header().Set("Allow", strings.Join(methods, ", "))
					httpx.WriteProblem(w, r, &httpx.Problem{Type: "about:blank", Title: "Method Not Allowed", Status: http.StatusMethodNotAllowed})
					return
				}
				httpx.WriteProblem(w, r, httpx.NotFound(""))
			default:
				httpx.WriteProblem(w, r, httpx.Validation(firstLine(err.Error())))
			}
		},
	})
}

// allowedMethods returns a lookup from a request path (without BasePath)
// to the methods the contract defines for it.
func allowedMethods(spec *openapi3.T) func(path string) []string {
	type entry struct {
		re      *regexp.Regexp
		params  int
		methods []string
	}
	param := regexp.MustCompile(`\\\{[^/]+?\\\}`)
	var entries []entry
	for tmpl, item := range spec.Paths.Map() {
		re := regexp.MustCompile("^" + param.ReplaceAllString(regexp.QuoteMeta(tmpl), "[^/]+") + "$")
		var methods []string
		for m := range item.Operations() {
			methods = append(methods, m)
		}
		sort.Strings(methods)
		entries = append(entries, entry{re: re, params: strings.Count(tmpl, "{"), methods: methods})
	}
	// Most specific first: /videos/uploads before /videos/{video_id}.
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].params < entries[j].params || (entries[i].params == entries[j].params && entries[i].re.String() < entries[j].re.String())
	})
	return func(path string) []string {
		for _, e := range entries {
			if e.re.MatchString(path) {
				return e.methods
			}
		}
		return nil
	}
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				slog.ErrorContext(r.Context(), "panic", "value", v, "request_id", httpx.RequestID(r.Context()))
				httpx.WriteProblem(w, r, fmt.Errorf("panic: %v", v))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// standing enforces account standing when a lookup is configured.
func standing(lookup authz.StandingLookup) func(http.Handler) http.Handler {
	if lookup == nil {
		return func(next http.Handler) http.Handler { return next }
	}
	return authz.StandingMiddleware(lookup, standingAllowed)
}

// standingAllowed is what a suspended or banned account may still do: read
// its own account and its moderation status, appeal, close the account or
// download its data, and read, open or answer its support tickets (ADR 0022,
// ADR 0023, ADR 0066).
func standingAllowed(r *http.Request) bool {
	p := strings.TrimPrefix(r.URL.Path, BasePath)
	if r.Method == http.MethodGet && (p == "/users/me" || p == "/account/status") {
		return true
	}
	if r.Method == http.MethodPost && p == "/appeals" {
		return true
	}
	return ownAccount(r.Method, p)
}

// ownAccount are the calls open to someone who cannot use Loop otherwise:
// support, closing or reopening the account, and downloading its data.
func ownAccount(method, path string) bool {
	return path == "/users/me/closure" || (method == http.MethodGet && path == "/users/me/export") ||
		path == "/support/tickets" || strings.HasPrefix(path, "/support/tickets/")
}

// closed refuses accounts their owner closed (ADR 0066), except for reading
// the account and ownAccount calls.
func closed(lookup func(context.Context, uuid.UUID) (bool, error)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if lookup == nil {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			path := strings.TrimPrefix(r.URL.Path, BasePath)
			p, err := authz.FromContext(r.Context())
			if err != nil || ownAccount(r.Method, path) || (r.Method == http.MethodGet && (path == "/users/me" || path == "/account/status")) {
				next.ServeHTTP(w, r)
				return
			}
			if is, err := lookup(r.Context(), p.UserID); err != nil {
				httpx.WriteProblem(w, r, err)
			} else if is {
				httpx.WriteProblem(w, r, httpx.AccountClosed())
			} else {
				next.ServeHTTP(w, r)
			}
		})
	}
}
