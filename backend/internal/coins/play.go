package coins

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// Google Play Billing for coin packs on Android (ADR 0051, decision D1).
// Google's policy requires Play Billing for digital goods sold in an app
// listed on Play, so the Android app buys packs through Play and hands the
// purchase token to Loop; Loop checks it with the Google Play Developer
// API, credits the coins once and consumes the purchase so it can be
// bought again. Refunds and chargebacks come from the voided purchases
// list, read hourly.

// PlayProvider is the provider name stored with Play purchases.
const PlayProvider = "google_play"

// PlayProductPrefix + coins is a pack's Play product id (coins_1400).
const PlayProductPrefix = "coins_"

var playTokenRE = regexp.MustCompile(`^[A-Za-z0-9._\-]{10,512}$`)

// PlayAccountID is what the app passes to Play as obfuscatedAccountId, so
// a purchase token only redeems for the account that bought it.
func PlayAccountID(user uuid.UUID) string {
	h := sha256.Sum256([]byte("loop-play:" + user.String()))
	return hex.EncodeToString(h[:])
}

// PlayPurchase is Google's view of one in-app purchase.
type PlayPurchase struct {
	OrderID          string
	PurchaseState    int // 0 purchased, 1 cancelled, 2 pending
	ConsumptionState int // 0 not consumed, 1 consumed
	AccountID        string
	Test             bool
}

// PlayVoided is a refunded or charged back Play purchase.
type PlayVoided struct {
	Token, OrderID string
	Reason         int // voidedReason; 7 is a chargeback
}

// PlayAPI is the part of the Google Play Developer API Loop uses.
type PlayAPI interface {
	Get(ctx context.Context, product, token string) (PlayPurchase, error)
	Consume(ctx context.Context, product, token string) error
	Voided(ctx context.Context, since time.Time) ([]PlayVoided, error)
}

// PlayClient calls the Google Play Developer API with a service account.
type PlayClient struct {
	Package string
	// ServiceAccountJSON is the key file Google gives for the service
	// account that Play Console links to the app.
	ServiceAccountJSON []byte
	// BaseURL and TokenURL are Google's unless testing.
	BaseURL, TokenURL string
	HTTP              *http.Client

	mu      sync.Mutex
	token   string
	expires time.Time
}

func (c *PlayClient) client() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func (c *PlayClient) accessToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token != "" && time.Until(c.expires) > time.Minute {
		return c.token, nil
	}
	var key struct {
		ClientEmail string `json:"client_email"`
		PrivateKey  string `json:"private_key"`
		TokenURI    string `json:"token_uri"`
	}
	if err := json.Unmarshal(c.ServiceAccountJSON, &key); err != nil || key.ClientEmail == "" || key.PrivateKey == "" {
		return "", errors.New("coins: play service account key is not valid")
	}
	tokenURL := c.TokenURL
	if tokenURL == "" {
		tokenURL = key.TokenURI
	}
	if tokenURL == "" {
		tokenURL = "https://oauth2.googleapis.com/token" // #nosec G101 -- Google's public token endpoint, not a credential
	}
	pk, err := jwt.ParseRSAPrivateKeyFromPEM([]byte(key.PrivateKey))
	if err != nil {
		return "", fmt.Errorf("coins: play service account key: %w", err)
	}
	now := time.Now()
	assertion, err := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"iss": key.ClientEmail, "scope": "https://www.googleapis.com/auth/androidpublisher",
		"aud": tokenURL, "iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
	}).SignedString(pk)
	if err != nil {
		return "", err
	}
	form := url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"}, "assertion": {assertion}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if err := c.send(req, &out); err != nil {
		return "", err
	}
	c.token, c.expires = out.AccessToken, now.Add(time.Duration(out.ExpiresIn)*time.Second)
	return c.token, nil
}

func (c *PlayClient) send(req *http.Request, out any) error {
	res, err := c.client().Do(req)
	if err != nil {
		return fmt.Errorf("coins: google play: %w", err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return err
	}
	if res.StatusCode/100 != 2 {
		return &PlayHTTPError{Status: res.StatusCode, Body: string(b)}
	}
	if out == nil || len(b) == 0 {
		return nil
	}
	return json.Unmarshal(b, out)
}

// PlayHTTPError is a non-2xx answer from Google.
type PlayHTTPError struct {
	Status int
	Body   string
}

func (e *PlayHTTPError) Error() string {
	return fmt.Sprintf("coins: google play HTTP %d: %.200s", e.Status, e.Body)
}

func (c *PlayClient) call(ctx context.Context, method, path string, out any) error {
	tok, err := c.accessToken(ctx)
	if err != nil {
		return err
	}
	base := c.BaseURL
	if base == "" {
		base = "https://androidpublisher.googleapis.com"
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(base, "/")+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	return c.send(req, out)
}

func (c *PlayClient) productPath(product, token string) string {
	return "/androidpublisher/v3/applications/" + url.PathEscape(c.Package) + "/purchases/products/" +
		url.PathEscape(product) + "/tokens/" + url.PathEscape(token)
}

// Get implements PlayAPI.
func (c *PlayClient) Get(ctx context.Context, product, token string) (PlayPurchase, error) {
	var out struct {
		OrderID                     string `json:"orderId"`
		PurchaseState               int    `json:"purchaseState"`
		ConsumptionState            int    `json:"consumptionState"`
		ObfuscatedExternalAccountID string `json:"obfuscatedExternalAccountId"`
		PurchaseType                *int   `json:"purchaseType"`
	}
	if err := c.call(ctx, http.MethodGet, c.productPath(product, token), &out); err != nil {
		return PlayPurchase{}, err
	}
	return PlayPurchase{OrderID: out.OrderID, PurchaseState: out.PurchaseState, ConsumptionState: out.ConsumptionState,
		AccountID: out.ObfuscatedExternalAccountID, Test: out.PurchaseType != nil && *out.PurchaseType == 0}, nil
}

// Consume implements PlayAPI.
func (c *PlayClient) Consume(ctx context.Context, product, token string) error {
	return c.call(ctx, http.MethodPost, c.productPath(product, token)+":consume", nil)
}

// Voided implements PlayAPI.
func (c *PlayClient) Voided(ctx context.Context, since time.Time) ([]PlayVoided, error) {
	var all []PlayVoided
	page := ""
	for range 50 {
		q := url.Values{"startTime": {strconv.FormatInt(since.UnixMilli(), 10)}, "maxResults": {"1000"}}
		if page != "" {
			q.Set("token", page)
		}
		var out struct {
			VoidedPurchases []struct {
				PurchaseToken string `json:"purchaseToken"`
				OrderID       string `json:"orderId"`
				VoidedReason  int    `json:"voidedReason"`
			} `json:"voidedPurchases"`
			TokenPagination struct {
				NextPageToken string `json:"nextPageToken"`
			} `json:"tokenPagination"`
		}
		path := "/androidpublisher/v3/applications/" + url.PathEscape(c.Package) + "/purchases/voidedpurchases?" + q.Encode()
		if err := c.call(ctx, http.MethodGet, path, &out); err != nil {
			return nil, err
		}
		for _, v := range out.VoidedPurchases {
			all = append(all, PlayVoided{Token: v.PurchaseToken, OrderID: v.OrderID, Reason: v.VoidedReason})
		}
		if page = out.TokenPagination.NextPageToken; page == "" {
			break
		}
	}
	return all, nil
}
