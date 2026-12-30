// Package authz authenticates callers from Keycloak access tokens and
// gives domain services the helpers they use to authorize in the service
// layer (roles, ownership and step-up MFA).
package authz

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// Realm roles used by the API.
const (
	RoleFinance = "finance"
	RoleAdmin   = "admin"
	// RoleStaff marks employees (support, moderation, engineering). It
	// grants nothing by itself beyond reading the API docs.
	RoleStaff = "staff"
	// RoleModerator reviews user reports and takes content down.
	RoleModerator = "moderator"
	// RoleSupport answers customer support tickets in the help desk.
	RoleSupport = "support"
	// RoleAds runs ads operations: advertiser verification and campaign
	// review in the business portal.
	RoleAds = "ads"
)

// Principal is the authenticated caller.
type Principal struct {
	UserID   uuid.UUID // Keycloak subject
	Username string
	Name     string
	Roles    []string
	ACR      string    // authentication context class of the login
	AuthTime time.Time // time of the last interactive login
	// BirthDate is the date of birth the user gave Keycloak, if any.
	BirthDate *time.Time
	// Country is the ISO 3166-1 alpha-2 country the user chose, if any.
	Country string
	// ExpiresAt is when the access token stops being valid. Long-lived
	// responses (the event stream) end there, so a revoked session cannot
	// keep listening.
	ExpiresAt time.Time
}

// Age is the caller's age in whole years at t; ok is false when no birth
// date is known.
func (p Principal) Age(t time.Time) (years int, ok bool) {
	if p.BirthDate == nil {
		return 0, false
	}
	return YearsOld(*p.BirthDate, t), true
}

// YearsOld is the age in whole years at t of someone born on b.
func YearsOld(b, t time.Time) int {
	years := t.Year() - b.Year()
	if t.Month() < b.Month() || (t.Month() == b.Month() && t.Day() < b.Day()) {
		years--
	}
	return years
}

// HasRole reports whether the caller holds role.
func (p Principal) HasRole(role string) bool { return slices.Contains(p.Roles, role) }

type ctxKey int

const principalKey ctxKey = iota

// WithPrincipal stores p in ctx.
func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalKey, p)
}

// FromContext returns the caller, or a 401 problem when there is none.
func FromContext(ctx context.Context) (Principal, error) {
	p, ok := ctx.Value(principalKey).(Principal)
	if !ok || p.UserID == uuid.Nil {
		return Principal{}, httpx.Unauthorized("")
	}
	return p, nil
}

// RequireRole returns the caller if they hold role, else a 403 problem.
func RequireRole(ctx context.Context, role string) (Principal, error) {
	p, err := FromContext(ctx)
	if err != nil {
		return p, err
	}
	if !p.HasRole(role) {
		return p, httpx.Forbidden("requires the " + role + " role")
	}
	return p, nil
}

// StepUpPolicy says what counts as a recent MFA login.
type StepUpPolicy struct {
	ACR    string        // required acr claim value
	MaxAge time.Duration // maximum age of the login
	Now    func() time.Time
}

// Check returns a 403 problem unless p logged in with MFA recently.
func (s StepUpPolicy) Check(p Principal) error {
	now := time.Now
	if s.Now != nil {
		now = s.Now
	}
	if p.ACR != s.ACR || p.AuthTime.IsZero() || now().Sub(p.AuthTime) > s.MaxAge {
		return httpx.Forbidden("step-up MFA required: sign in again with MFA")
	}
	return nil
}
