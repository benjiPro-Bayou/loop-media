package authz

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// Verifier turns a bearer token into a Principal.
type Verifier interface {
	Verify(ctx context.Context, token string) (Principal, error)
}

// JWTVerifier validates Keycloak access tokens: signature from JWKS,
// issuer, audience, expiry, and an allow-list of algorithms.
type JWTVerifier struct {
	Keyfunc  jwt.Keyfunc
	Issuer   string
	Audience string
	Leeway   time.Duration
}

type keycloakClaims struct {
	jwt.RegisteredClaims
	PreferredUsername string `json:"preferred_username"`
	Name              string `json:"name"`
	ACR               string `json:"acr"`
	AuthTime          int64  `json:"auth_time"`
	Birthdate         string `json:"birthdate"` // OIDC standard claim, YYYY-MM-DD
	Country           string `json:"country"`   // ISO 3166-1 alpha-2, from the user profile
	RealmAccess       struct {
		Roles []string `json:"roles"`
	} `json:"realm_access"`
}

// Verify implements Verifier.
func (v *JWTVerifier) Verify(_ context.Context, raw string) (Principal, error) {
	var c keycloakClaims
	_, err := jwt.ParseWithClaims(raw, &c, v.Keyfunc,
		jwt.WithValidMethods([]string{"RS256", "ES256"}),
		jwt.WithIssuer(v.Issuer),
		jwt.WithAudience(v.Audience),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(v.Leeway),
	)
	if err != nil {
		return Principal{}, err
	}
	id, err := uuid.Parse(c.Subject)
	if err != nil {
		return Principal{}, errors.New("subject is not a UUID")
	}
	p := Principal{
		UserID: id, Username: c.PreferredUsername, Name: c.Name,
		Roles: c.RealmAccess.Roles, ACR: c.ACR,
	}
	if c.ExpiresAt != nil {
		p.ExpiresAt = c.ExpiresAt.Time
	}
	if c.AuthTime > 0 {
		p.AuthTime = time.Unix(c.AuthTime, 0)
	}
	if d, err := time.Parse(time.DateOnly, c.Birthdate); err == nil {
		p.BirthDate = &d
	}
	if len(c.Country) == 2 && c.Country[0] >= 'A' && c.Country[0] <= 'Z' && c.Country[1] >= 'A' && c.Country[1] <= 'Z' {
		p.Country = c.Country
	}
	return p, nil
}

// Middleware authenticates every request that reaches it. Requests without
// a valid bearer token get a 401 problem; the reason is not disclosed.
func Middleware(v Verifier) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := r.Header.Get("Authorization")
			token, ok := strings.CutPrefix(h, "Bearer ")
			if !ok || token == "" {
				w.Header().Set("WWW-Authenticate", `Bearer`)
				httpx.WriteProblem(w, r, httpx.Unauthorized(""))
				return
			}
			p, err := v.Verify(r.Context(), token)
			if err != nil {
				w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
				httpx.WriteProblem(w, r, httpx.Unauthorized(""))
				return
			}
			next.ServeHTTP(w, r.WithContext(WithPrincipal(r.Context(), p)))
		})
	}
}

// Scope returns the caller's user ID for keying per-user state such as
// idempotency keys. It returns "" for anonymous requests.
func Scope(r *http.Request) string {
	p, err := FromContext(r.Context())
	if err != nil {
		return ""
	}
	return p.UserID.String()
}
