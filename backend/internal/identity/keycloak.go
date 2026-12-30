// Package identity manages staff roles (ADR 0026). Keycloak holds the
// roles; this package reads and changes them through the Keycloak admin
// API with a dedicated service account, and keeps access requests for
// sensitive roles that need a second administrator.
package identity

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// StaffUser is a Keycloak user as the roles screen needs it.
type StaffUser struct {
	ID        uuid.UUID
	Username  string
	Email     string
	Enabled   bool
	OTP       bool // has an OTP app enrolled
	CreatedAt time.Time
}

// Security is the realm's sign-in policy, read-only on the screen.
type Security struct {
	StepUpForStaff      bool
	PasswordPolicy      string
	BruteForceProtected bool
	FailureFactor       int
	SessionIdle         time.Duration
	SessionMax          time.Duration
	AccessTokenLifespan time.Duration
	RefreshTokenRotates bool
	RegistrationAllowed bool
}

// Directory is the part of Keycloak's admin API this package uses.
type Directory interface {
	RoleMembers(ctx context.Context, role string) ([]StaffUser, error)
	User(ctx context.Context, id uuid.UUID) (StaffUser, error)
	// UserByUsername finds a user by exact username; 404 when none.
	UserByUsername(ctx context.Context, username string) (StaffUser, error)
	UserRoles(ctx context.Context, id uuid.UUID) ([]string, error)
	AddRole(ctx context.Context, id uuid.UUID, role string) error
	RemoveRole(ctx context.Context, id uuid.UUID, role string) error
	RequireOTP(ctx context.Context, id uuid.UUID) error
	Logout(ctx context.Context, id uuid.UUID) error
	Security(ctx context.Context) (Security, error)
}

// BirthDates reads users' dates of birth. Keycloak is the only place that
// keeps them (ADR 0020).
type BirthDates interface {
	// BirthDate is nil when the user gave none; 404 for an unknown user.
	BirthDate(ctx context.Context, id uuid.UUID) (*time.Time, error)
}

// KeycloakConfig points at the admin API. An empty URL turns roles off.
type KeycloakConfig struct {
	URL          string // e.g. http://keycloak:8080/auth
	Realm        string
	ClientID     string
	ClientSecret string
}

// ReadSecret reads the service account's secret from a Vault-rendered file.
func ReadSecret(path string) (string, error) {
	b, err := os.ReadFile(path) // #nosec G304 -- path comes from configuration, not from a request
	return strings.TrimSpace(string(b)), err
}

// NewKeycloak returns the Directory over Keycloak's admin REST API.
func NewKeycloak(cfg KeycloakConfig) *Keycloak {
	return &Keycloak{cfg: cfg, base: strings.TrimRight(cfg.URL, "/"), http: &http.Client{Timeout: 10 * time.Second}}
}

// Keycloak implements Directory.
type Keycloak struct {
	cfg   KeycloakConfig
	base  string
	http  *http.Client
	mu    sync.Mutex
	token string
	exp   time.Time
}

var errUnavailable = httpx.Unavailable("directory-unavailable", "Staff directory unavailable", "Keycloak's admin API did not answer. Try again in a moment.")

func (k *Keycloak) bearer(ctx context.Context) (string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.token != "" && time.Now().Before(k.exp) {
		return k.token, nil
	}
	form := url.Values{"grant_type": {"client_credentials"}, "client_id": {k.cfg.ClientID}, "client_secret": {k.cfg.ClientSecret}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, k.base+"/realms/"+url.PathEscape(k.cfg.Realm)+"/protocol/openid-connect/token", strings.NewReader(form.Encode())) // #nosec G704 -- operator-configured Keycloak URL and realm
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := k.http.Do(req) // #nosec G704 -- request built above for the configured Keycloak
	if err != nil {
		return "", errUnavailable
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("keycloak token: status %d", res.StatusCode)
	}
	var t struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&t); err != nil {
		return "", err
	}
	k.token, k.exp = t.AccessToken, time.Now().Add(time.Duration(t.ExpiresIn)*time.Second-30*time.Second)
	return k.token, nil
}

// call sends a request to /admin/realms/{realm}{path} and decodes a JSON
// answer into out when out is not nil.
func (k *Keycloak) call(ctx context.Context, method, path string, body, out any) (int, error) {
	status, err := k.try(ctx, method, path, body, out)
	if status == http.StatusUnauthorized {
		// The cached token may predate a change to the client (for example
		// its scopes): drop it and try once more with a new one.
		k.mu.Lock()
		k.token = ""
		k.mu.Unlock()
		status, err = k.try(ctx, method, path, body, out)
	}
	return status, err
}

func (k *Keycloak) try(ctx context.Context, method, path string, body, out any) (int, error) {
	tok, err := k.bearer(ctx)
	if err != nil {
		return 0, err
	}
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, k.base+"/admin/realms/"+url.PathEscape(k.cfg.Realm)+path, rd) // #nosec G704 -- operator-configured host; callers escape every path and query value
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := k.http.Do(req) // #nosec G704 -- request built above for the configured Keycloak
	if err != nil {
		return 0, errUnavailable
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return res.StatusCode, httpx.NotFound("user not found")
	}
	if res.StatusCode >= 300 {
		return res.StatusCode, fmt.Errorf("keycloak %s %s: status %d", method, path, res.StatusCode)
	}
	if out != nil {
		return res.StatusCode, json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(out)
	}
	return res.StatusCode, nil
}

type kcUser struct {
	ID               string `json:"id"`
	Username         string `json:"username"`
	Email            string `json:"email"`
	Enabled          bool   `json:"enabled"`
	TOTP             bool   `json:"totp"`
	CreatedTimestamp int64  `json:"createdTimestamp"`
}

func (u kcUser) staff() StaffUser {
	id, _ := uuid.Parse(u.ID)
	return StaffUser{ID: id, Username: u.Username, Email: u.Email, Enabled: u.Enabled, OTP: u.TOTP, CreatedAt: time.UnixMilli(u.CreatedTimestamp).UTC()}
}

// RoleMembers implements Directory. At most 1,000 members per role.
func (k *Keycloak) RoleMembers(ctx context.Context, role string) ([]StaffUser, error) {
	var us []kcUser
	if _, err := k.call(ctx, http.MethodGet, "/roles/"+url.PathEscape(role)+"/users?first=0&max=1000&briefRepresentation=false", nil, &us); err != nil {
		return nil, err
	}
	out := make([]StaffUser, 0, len(us))
	for _, u := range us {
		out = append(out, u.staff())
	}
	return out, nil
}

// User implements Directory.
func (k *Keycloak) User(ctx context.Context, id uuid.UUID) (StaffUser, error) {
	var u kcUser
	if _, err := k.call(ctx, http.MethodGet, "/users/"+id.String(), nil, &u); err != nil {
		return StaffUser{}, err
	}
	return u.staff(), nil
}

// UserByUsername implements Directory.
func (k *Keycloak) UserByUsername(ctx context.Context, username string) (StaffUser, error) {
	var us []kcUser
	if _, err := k.call(ctx, http.MethodGet, "/users?exact=true&briefRepresentation=false&username="+url.QueryEscape(username), nil, &us); err != nil {
		return StaffUser{}, err
	}
	for _, u := range us {
		if strings.EqualFold(u.Username, username) {
			return u.staff(), nil
		}
	}
	return StaffUser{}, httpx.NotFound("user not found")
}

type kcRole struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// BirthDate returns the date of birth a user gave at sign-up or in their
// account settings, or nil when they gave none.
func (k *Keycloak) BirthDate(ctx context.Context, id uuid.UUID) (*time.Time, error) {
	var u struct {
		Attributes map[string][]string `json:"attributes"`
	}
	if _, err := k.call(ctx, http.MethodGet, "/users/"+id.String(), nil, &u); err != nil {
		return nil, err
	}
	if v := u.Attributes["birthdate"]; len(v) > 0 {
		if d, err := time.Parse(time.DateOnly, v[0]); err == nil {
			return &d, nil
		}
	}
	return nil, nil
}

// UserRoles implements Directory: the realm roles assigned directly.
func (k *Keycloak) UserRoles(ctx context.Context, id uuid.UUID) ([]string, error) {
	var rs []kcRole
	if _, err := k.call(ctx, http.MethodGet, "/users/"+id.String()+"/role-mappings/realm", nil, &rs); err != nil {
		return nil, err
	}
	out := make([]string, len(rs))
	for i, r := range rs {
		out[i] = r.Name
	}
	return out, nil
}

func (k *Keycloak) role(ctx context.Context, name string) (kcRole, error) {
	var r kcRole
	_, err := k.call(ctx, http.MethodGet, "/roles/"+url.PathEscape(name), nil, &r)
	return r, err
}

// AddRole implements Directory.
func (k *Keycloak) AddRole(ctx context.Context, id uuid.UUID, role string) error {
	r, err := k.role(ctx, role)
	if err != nil {
		return err
	}
	_, err = k.call(ctx, http.MethodPost, "/users/"+id.String()+"/role-mappings/realm", []kcRole{r}, nil)
	return err
}

// RemoveRole implements Directory.
func (k *Keycloak) RemoveRole(ctx context.Context, id uuid.UUID, role string) error {
	r, err := k.role(ctx, role)
	if err != nil {
		return err
	}
	_, err = k.call(ctx, http.MethodDelete, "/users/"+id.String()+"/role-mappings/realm", []kcRole{r}, nil)
	return err
}

// RequireOTP implements Directory: a user without an OTP app must enrol
// one at the next sign-in.
func (k *Keycloak) RequireOTP(ctx context.Context, id uuid.UUID) error {
	var u struct {
		TOTP            bool     `json:"totp"`
		RequiredActions []string `json:"requiredActions"`
	}
	if _, err := k.call(ctx, http.MethodGet, "/users/"+id.String(), nil, &u); err != nil {
		return err
	}
	if u.TOTP {
		return nil
	}
	for _, a := range u.RequiredActions {
		if a == "CONFIGURE_TOTP" {
			return nil
		}
	}
	_, err := k.call(ctx, http.MethodPut, "/users/"+id.String(), map[string]any{"requiredActions": append(u.RequiredActions, "CONFIGURE_TOTP")}, nil)
	return err
}

// Logout implements Directory: ends every session, so refresh tokens stop
// working and a removed role is gone within one access-token lifetime.
func (k *Keycloak) Logout(ctx context.Context, id uuid.UUID) error {
	_, err := k.call(ctx, http.MethodPost, "/users/"+id.String()+"/logout", nil, nil)
	return err
}

// Security implements Directory.
func (k *Keycloak) Security(ctx context.Context) (Security, error) {
	var r struct {
		PasswordPolicy      string `json:"passwordPolicy"`
		BruteForceProtected bool   `json:"bruteForceProtected"`
		FailureFactor       int    `json:"failureFactor"`
		SSOSessionIdle      int    `json:"ssoSessionIdleTimeout"`
		SSOSessionMax       int    `json:"ssoSessionMaxLifespan"`
		AccessTokenLifespan int    `json:"accessTokenLifespan"`
		RevokeRefreshToken  bool   `json:"revokeRefreshToken"`
		RegistrationAllowed bool   `json:"registrationAllowed"`
	}
	if _, err := k.call(ctx, http.MethodGet, "", nil, &r); err != nil {
		return Security{}, err
	}
	return Security{StepUpForStaff: true, PasswordPolicy: r.PasswordPolicy, BruteForceProtected: r.BruteForceProtected, FailureFactor: r.FailureFactor,
		SessionIdle: time.Duration(r.SSOSessionIdle) * time.Second, SessionMax: time.Duration(r.SSOSessionMax) * time.Second,
		AccessTokenLifespan: time.Duration(r.AccessTokenLifespan) * time.Second, RefreshTokenRotates: r.RevokeRefreshToken,
		RegistrationAllowed: r.RegistrationAllowed}, nil
}

// CreatePhoneUser implements PhoneAccounts (ADR 0052): an enabled user
// whose username is the verified number, with the number in the
// phone_number attributes and the chosen password.
func (k *Keycloak) CreatePhoneUser(ctx context.Context, phone, password, firstName, lastName string) (uuid.UUID, error) {
	body := map[string]any{
		"username": phone, "enabled": true, "firstName": firstName, "lastName": lastName,
		"attributes":  map[string][]string{"phone_number": {phone}, "phone_number_verified": {"true"}},
		"credentials": []map[string]any{{"type": "password", "value": password, "temporary": false}},
	}
	status, err := k.call(ctx, http.MethodPost, "/users", body, nil)
	if status == http.StatusConflict {
		return uuid.Nil, httpx.Conflict("this number already has a Loop account; sign in instead")
	}
	if status == http.StatusBadRequest {
		// Keycloak refuses passwords that break the realm's policy.
		return uuid.Nil, httpx.Unprocessable("password-policy", "Password not accepted", "choose a longer password that you do not use anywhere else")
	}
	if err != nil {
		return uuid.Nil, err
	}
	u, err := k.UserByUsername(ctx, phone)
	if err != nil {
		return uuid.Nil, err
	}
	return u.ID, nil
}

// DeleteUser deletes a sign-in account (ADR 0066). One that is already gone
// is fine.
func (k *Keycloak) DeleteUser(ctx context.Context, id uuid.UUID) error {
	status, err := k.call(ctx, http.MethodDelete, "/users/"+id.String(), nil, nil)
	if status == http.StatusNotFound {
		return nil
	}
	return err
}
