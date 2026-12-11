// Package push sends push notifications through Firebase Cloud Messaging's
// HTTP v1 API (ADR 0031). It authenticates as a Google service account: a
// JWT signed with the account's private key is exchanged for an OAuth
// access token at the account's token_uri. The service-account file comes
// from Vault, never from code or environment values.
package push

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

// Message is one notification to one device token.
type Message struct {
	Token string
	Title string
	Body  string
	Data  map[string]string // for deep links; string values only (FCM rule)
}

// ErrUnregistered means the token is no longer valid; forget it.
var ErrUnregistered = errors.New("push token unregistered")

// Sender delivers messages.
type Sender interface {
	Send(ctx context.Context, m Message) error
}

// ServiceAccount is the subset of a Google service-account JSON file FCM
// needs.
type ServiceAccount struct {
	ProjectID   string `json:"project_id"`
	ClientEmail string `json:"client_email"`
	PrivateKey  string `json:"private_key"`
	TokenURI    string `json:"token_uri"`
}

// Config points at FCM. BaseURL defaults to https://fcm.googleapis.com.
type Config struct {
	CredentialsFile string
	BaseURL         string
	HTTP            *http.Client
}

// FCM is a Sender for FCM HTTP v1.
type FCM struct {
	sa   ServiceAccount
	key  *rsa.PrivateKey
	send string // messages:send URL
	http *http.Client

	mu     sync.Mutex
	token  string
	expiry time.Time
}

const scope = "https://www.googleapis.com/auth/firebase.messaging"

// New reads the service account and returns a sender.
func New(cfg Config) (*FCM, error) {
	raw, err := os.ReadFile(cfg.CredentialsFile)
	if err != nil {
		return nil, fmt.Errorf("fcm credentials: %w", err)
	}
	var sa ServiceAccount
	if err := json.Unmarshal(raw, &sa); err != nil {
		return nil, fmt.Errorf("fcm credentials: %w", err)
	}
	if sa.ProjectID == "" || sa.ClientEmail == "" || sa.TokenURI == "" {
		return nil, errors.New("fcm credentials: project_id, client_email and token_uri are required")
	}
	block, _ := pem.Decode([]byte(sa.PrivateKey))
	if block == nil {
		return nil, errors.New("fcm credentials: no private key")
	}
	k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("fcm credentials: %w", err)
	}
	key, ok := k.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("fcm credentials: the private key is not RSA")
	}
	base := strings.TrimRight(cfg.BaseURL, "/")
	if base == "" {
		base = "https://fcm.googleapis.com"
	}
	hc := cfg.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 15 * time.Second}
	}
	return &FCM{sa: sa, key: key, http: hc, send: base + "/v1/projects/" + url.PathEscape(sa.ProjectID) + "/messages:send"}, nil
}

// accessToken returns a cached OAuth token, refreshed 5 minutes early.
func (f *FCM) accessToken(ctx context.Context) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.token != "" && time.Until(f.expiry) > 5*time.Minute {
		return f.token, nil
	}
	now := time.Now()
	assertion, err := f.assertion(now)
	if err != nil {
		return "", err
	}
	form := url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"}, "assertion": {assertion}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, f.sa.TokenURI, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := f.http.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("fcm token: %s", res.Status)
	}
	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&out); err != nil || out.AccessToken == "" {
		return "", fmt.Errorf("fcm token: bad response")
	}
	f.token, f.expiry = out.AccessToken, now.Add(time.Duration(out.ExpiresIn)*time.Second)
	return f.token, nil
}

// assertion is the RS256 JWT for the token exchange.
func (f *FCM) assertion(now time.Time) (string, error) {
	enc := base64.RawURLEncoding
	header := enc.EncodeToString([]byte(`{"alg":"RS256","typ":"JWT"}`))
	claims, err := json.Marshal(map[string]any{"iss": f.sa.ClientEmail, "scope": scope, "aud": f.sa.TokenURI,
		"iat": now.Unix(), "exp": now.Add(time.Hour).Unix()})
	if err != nil {
		return "", err
	}
	signing := header + "." + enc.EncodeToString(claims)
	sum := sha256.Sum256([]byte(signing))
	sig, err := rsa.SignPKCS1v15(rand.Reader, f.key, crypto.SHA256, sum[:])
	if err != nil {
		return "", err
	}
	return signing + "." + enc.EncodeToString(sig), nil
}

// Send delivers m. ErrUnregistered means the token should be forgotten; any
// other error can be retried.
func (f *FCM) Send(ctx context.Context, m Message) error {
	tok, err := f.accessToken(ctx)
	if err != nil {
		return err
	}
	body, err := json.Marshal(map[string]any{"message": map[string]any{
		"token":        m.Token,
		"notification": map[string]string{"title": m.Title, "body": m.Body},
		"data":         m.Data,
		"android":      map[string]any{"priority": "HIGH"},
	}})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, f.send, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	res, err := f.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusOK {
		return nil
	}
	var e struct {
		Error struct {
			Status  string `json:"status"`
			Details []struct {
				ErrorCode string `json:"errorCode"`
			} `json:"details"`
		} `json:"error"`
	}
	_ = json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&e)
	code := e.Error.Status
	for _, d := range e.Error.Details {
		if d.ErrorCode != "" {
			code = d.ErrorCode
		}
	}
	switch {
	case res.StatusCode == http.StatusNotFound || code == "UNREGISTERED":
		return ErrUnregistered
	case res.StatusCode == http.StatusBadRequest && code == "INVALID_ARGUMENT":
		return ErrUnregistered // malformed token: retrying cannot help
	case res.StatusCode == http.StatusUnauthorized:
		f.mu.Lock()
		f.token = ""
		f.mu.Unlock()
	}
	return fmt.Errorf("fcm send: %s %s", res.Status, code)
}
