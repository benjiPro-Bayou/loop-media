package httpx

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// RateDecision is the outcome of one rate-limit check.
type RateDecision struct {
	Limit     int
	Remaining int
	Reset     time.Duration // until the window resets
	Allowed   bool
}

// RateLimiter counts requests per key in fixed windows.
type RateLimiter interface {
	Allow(ctx context.Context, key string) (RateDecision, error)
}

// RedisRateLimiter is a fixed-window counter in Redis, shared by every
// core-api replica. Keys expire with their window.
type RedisRateLimiter struct {
	Client *redis.Client
	Limit  int
	Window time.Duration
	Prefix string
}

var incrScript = redis.NewScript(`
local n = redis.call('INCR', KEYS[1])
if n == 1 then redis.call('PEXPIRE', KEYS[1], ARGV[1]) end
return {n, redis.call('PTTL', KEYS[1])}
`)

// Allow implements RateLimiter.
func (l *RedisRateLimiter) Allow(ctx context.Context, key string) (RateDecision, error) {
	res, err := incrScript.Run(ctx, l.Client, []string{l.Prefix + key}, l.Window.Milliseconds()).Int64Slice()
	if err != nil {
		return RateDecision{}, err
	}
	n, ttl := int(res[0]), time.Duration(res[1])*time.Millisecond
	if ttl < 0 {
		ttl = l.Window
	}
	rem := max(l.Limit-n, 0)
	return RateDecision{Limit: l.Limit, Remaining: rem, Reset: ttl, Allowed: n <= l.Limit}, nil
}

// RateLimitMiddleware sets RateLimit-Limit, RateLimit-Remaining and
// RateLimit-Reset on every response and answers 429 with Retry-After once
// the caller's window is used up. key identifies the caller (user ID after
// authentication). If the limiter is unavailable the request is allowed:
// rate limiting must not take the API down (the edge keeps its per-IP limit).
func RateLimitMiddleware(l RateLimiter, key func(*http.Request) string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			k := key(r)
			if k == "" {
				next.ServeHTTP(w, r)
				return
			}
			d, err := l.Allow(r.Context(), k)
			if err != nil {
				next.ServeHTTP(w, r)
				return
			}
			reset := strconv.Itoa(int((d.Reset + time.Second - 1) / time.Second))
			h := w.Header()
			h.Set("RateLimit-Limit", strconv.Itoa(d.Limit))
			h.Set("RateLimit-Remaining", strconv.Itoa(d.Remaining))
			h.Set("RateLimit-Reset", reset)
			if !d.Allowed {
				h.Set("Retry-After", reset)
				WriteProblem(w, r, &Problem{Type: ProblemTypeBase + "rate-limited", Title: "Too many requests",
					Status: http.StatusTooManyRequests, Detail: "retry after the time in Retry-After"})
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
