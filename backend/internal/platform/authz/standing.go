package authz

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// Account standing set by moderators (ADR 0022).
const (
	StandingRestricted = "restricted"
	StandingSuspended  = "suspended"
	StandingBanned     = "banned"
)

// Standing is the enforcement in force on an account. The zero value is
// good standing.
type Standing struct {
	Status string
	Reason string
	Until  *time.Time
}

// StandingLookup returns an account's standing.
type StandingLookup func(ctx context.Context, userID uuid.UUID) (Standing, error)

type standingKey struct{}

// StandingMiddleware looks up the caller's standing after authentication.
// Suspended and banned accounts are refused everywhere except the routes
// allow lets through (reading their own account, contacting support).
// Restricted accounts pass; services refuse what a restriction covers
// with RequireNotRestricted.
func StandingMiddleware(lookup StandingLookup, allow func(*http.Request) bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, err := FromContext(r.Context())
			if err != nil {
				next.ServeHTTP(w, r)
				return
			}
			st, err := lookup(r.Context(), p.UserID)
			if err != nil {
				httpx.WriteProblem(w, r, err)
				return
			}
			if (st.Status == StandingSuspended || st.Status == StandingBanned) && !allow(r) {
				httpx.WriteProblem(w, r, standingProblem(st))
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), standingKey{}, st)))
		})
	}
}

// StandingFrom returns the caller's standing as the middleware found it.
func StandingFrom(ctx context.Context) Standing {
	st, _ := ctx.Value(standingKey{}).(Standing)
	return st
}

// RequireNotRestricted refuses posting (uploads, comments, messages, LIVE)
// for an account that is not in good standing.
func RequireNotRestricted(ctx context.Context) error {
	if st := StandingFrom(ctx); st.Status != "" {
		return standingProblem(st)
	}
	return nil
}

func standingProblem(st Standing) error {
	until := ""
	if st.Until != nil {
		until = " until " + st.Until.UTC().Format("2 Jan 2006 15:04 UTC")
	}
	switch st.Status {
	case StandingBanned:
		return httpx.AccountStanding("Account banned", "This account was banned for breaking the Community Guidelines ("+st.Reason+"). You can contact support.")
	case StandingSuspended:
		return httpx.AccountStanding("Account suspended", "This account is suspended"+until+" ("+st.Reason+"). You can contact support.")
	default:
		return httpx.AccountStanding("Account restricted", "Posting is turned off for this account"+until+" ("+st.Reason+").")
	}
}
