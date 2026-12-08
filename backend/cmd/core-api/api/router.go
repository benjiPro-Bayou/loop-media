package api

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/go-chi/chi/v5"
	validator "github.com/oapi-codegen/nethttp-middleware"

	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// BasePath is where the versioned API is mounted.
const BasePath = "/v1"

// RouterDeps wires the router.
type RouterDeps struct {
	Services    Services
	Verifier    authz.Verifier
	Idempotency httpx.IdempotencyStore
	RateLimiter httpx.RateLimiter
	CORS        httpx.CORS
	// Ready reports whether dependencies (database) are reachable.
	Ready func(context.Context) error
}

// NewRouter builds core-api's HTTP handler.
//
// Every route: request ID, security headers, panic recovery, CORS (so
// preflights are answered before authentication).
// /v1 adds: JSON-only bodies, authentication, per-user rate limit, OpenAPI
// request validation, idempotency, then the generated strict handler.
func NewRouter(d RouterDeps) (http.Handler, error) {
	spec, err := GetSwagger()
	if err != nil {
		return nil, fmt.Errorf("load embedded spec: %w", err)
	}

	r := chi.NewRouter()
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

	strict := NewStrictHandlerWithOptions(&Handlers{S: d.Services}, nil, StrictHTTPServerOptions{
		RequestErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			httpx.WriteProblem(w, r, httpx.Validation(err.Error()))
		},
		ResponseErrorHandlerFunc: httpx.WriteProblem,
	})

	r.Route(BasePath, func(v1 chi.Router) {
		v1.Use(
			httpx.JSONBodyMiddleware(httpx.DefaultMaxBodyBytes),
			authz.Middleware(d.Verifier),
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

// requestValidator validates every request against the contract and
// renders failures as problem+json. Authentication is done by
// authz.Middleware, so the validator's security check is a no-op.
func requestValidator(spec *openapi3.T) func(http.Handler) http.Handler {
	return validator.OapiRequestValidatorWithOptions(spec, &validator.Options{
		Prefix:               BasePath,
		DoNotValidateServers: true,
		Options: openapi3filter.Options{
			AuthenticationFunc: openapi3filter.NoopAuthenticationFunc,
			MultiError:         false,
		},
		ErrorHandlerWithOpts: func(_ context.Context, err error, w http.ResponseWriter, r *http.Request, opts validator.ErrorHandlerOpts) {
			switch opts.StatusCode {
			case http.StatusNotFound:
				httpx.WriteProblem(w, r, httpx.NotFound(""))
			case http.StatusMethodNotAllowed:
				httpx.WriteProblem(w, r, &httpx.Problem{Type: "about:blank", Title: "Method Not Allowed", Status: http.StatusMethodNotAllowed})
			default:
				httpx.WriteProblem(w, r, httpx.Validation(firstLine(err.Error())))
			}
		},
	})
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
