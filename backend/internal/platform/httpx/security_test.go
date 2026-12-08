package httpx

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSecurityHeadersSetAndServerHeadersStripped(t *testing.T) {
	h := SecurityHeadersMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Server", "nginx/1.0")
		w.Header().Set("X-Powered-By", "Go")
		w.WriteHeader(http.StatusTeapot)
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	for k, v := range SecurityHeaders {
		if rec.Header().Get(k) != v {
			t.Errorf("%s = %q", k, rec.Header().Get(k))
		}
	}
	if rec.Header().Get("Server") != "" || rec.Header().Get("X-Powered-By") != "" {
		t.Fatal("server details not stripped")
	}
}

func TestCORSNeverAllowsWildcard(t *testing.T) {
	c := NewCORS([]string{"*", " https://a.example ", ""})
	if c.AllowedOrigins["*"] || !c.AllowedOrigins["https://a.example"] || len(c.AllowedOrigins) != 1 {
		t.Fatalf("origins = %v", c.AllowedOrigins)
	}
}

type fakeLimiter struct {
	d   RateDecision
	err error
}

func (f fakeLimiter) Allow(context.Context, string) (RateDecision, error) { return f.d, f.err }

func TestRateLimitMiddleware(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	key := func(*http.Request) string { return "u1" }
	run := func(l RateLimiter) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		RateLimitMiddleware(l, key)(ok).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		return rec
	}
	rec := run(fakeLimiter{d: RateDecision{Limit: 10, Remaining: 9, Reset: 1500 * time.Millisecond, Allowed: true}})
	if rec.Code != 204 || rec.Header().Get("RateLimit-Limit") != "10" || rec.Header().Get("RateLimit-Remaining") != "9" || rec.Header().Get("RateLimit-Reset") != "2" {
		t.Fatalf("allowed: %d %v", rec.Code, rec.Header())
	}
	rec = run(fakeLimiter{d: RateDecision{Limit: 10, Remaining: 0, Reset: 30 * time.Second}})
	if rec.Code != 429 || rec.Header().Get("Retry-After") != "30" || rec.Header().Get("Content-Type") != "application/problem+json" {
		t.Fatalf("limited: %d %v", rec.Code, rec.Header())
	}
	// A limiter outage must not take the API down.
	if rec = run(fakeLimiter{err: errors.New("redis down")}); rec.Code != 204 {
		t.Fatalf("fail open: %d", rec.Code)
	}
}
