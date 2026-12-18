package coins

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func TestPlayClient(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	pemKey := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	var tokens, consumed int
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		tok, err := jwt.Parse(r.Form.Get("assertion"), func(*jwt.Token) (any, error) { return &key.PublicKey, nil })
		if err != nil || tok.Claims.(jwt.MapClaims)["iss"] != "loop@test.iam" {
			http.Error(w, "bad assertion", 400)
			return
		}
		tokens++
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "at-1", "expires_in": 3600})
	})
	const base = "/androidpublisher/v3/applications/app.loop/purchases/"
	auth := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer at-1" {
				http.Error(w, "no", 401)
				return
			}
			h(w, r)
		}
	}
	mux.HandleFunc("GET "+base+"products/coins_1400/tokens/tok.abcdefghij", auth(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"orderId":"GPA.1","purchaseState":0,"consumptionState":0,"obfuscatedExternalAccountId":"acct","purchaseType":0}`))
	}))
	mux.HandleFunc("POST "+base+"products/coins_1400/tokens/tok.abcdefghij:consume", auth(func(w http.ResponseWriter, _ *http.Request) {
		consumed++
	}))
	mux.HandleFunc("GET "+base+"voidedpurchases", auth(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("token") == "" {
			_, _ = w.Write([]byte(`{"voidedPurchases":[{"purchaseToken":"a","orderId":"1","voidedReason":7}],"tokenPagination":{"nextPageToken":"p2"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"voidedPurchases":[{"purchaseToken":"b","orderId":"2","voidedReason":1}]}`))
	}))
	mux.HandleFunc("GET "+base+"products/coins_1400/tokens/tok.missing123", auth(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"error":{"code":404}}`, 404)
	}))
	srv := httptest.NewServer(mux)
	defer srv.Close()
	sa, _ := json.Marshal(map[string]string{"client_email": "loop@test.iam", "private_key": string(pemKey)})
	c := &PlayClient{Package: "app.loop", ServiceAccountJSON: sa, BaseURL: srv.URL, TokenURL: srv.URL + "/token"}

	p, err := c.Get(t.Context(), "coins_1400", "tok.abcdefghij")
	if err != nil || p.OrderID != "GPA.1" || p.AccountID != "acct" || !p.Test || p.PurchaseState != 0 {
		t.Fatalf("get = %+v, %v", p, err)
	}
	if err := c.Consume(t.Context(), "coins_1400", "tok.abcdefghij"); err != nil || consumed != 1 {
		t.Fatalf("consume: %v (%d)", err, consumed)
	}
	v, err := c.Voided(t.Context(), time.Now().Add(-time.Hour))
	if err != nil || len(v) != 2 || v[0].Reason != 7 || v[1].Token != "b" {
		t.Fatalf("voided = %+v, %v", v, err)
	}
	_, err = c.Get(t.Context(), "coins_1400", "tok.missing123")
	if he, ok := err.(*PlayHTTPError); !ok || he.Status != 404 {
		t.Fatalf("missing: %v", err)
	}
	if tokens != 1 {
		t.Fatalf("access token fetched %d times, want cached", tokens)
	}
}

func TestPlayIDs(t *testing.T) {
	if c, ok := playProductCoins("coins_1400"); !ok || c != 1400 {
		t.Fatal("coins_1400")
	}
	for _, bad := range []string{"coins_", "coins_01400", "coins_-1", "gems_1", "coins_99999999"} {
		if _, ok := playProductCoins(bad); ok {
			t.Fatalf("%q accepted", bad)
		}
	}
	a, b := PlayAccountID(uuid.New()), PlayAccountID(uuid.New())
	if a == b || len(a) != 64 || strings.ContainsAny(a, "-") {
		t.Fatal("account ids")
	}
}
