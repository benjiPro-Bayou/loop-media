package push

import (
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
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestFCM(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKCS8PrivateKey(key)
	var tokenCalls, sends atomic.Int32
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			tokenCalls.Add(1)
			_ = r.ParseForm()
			parts := strings.Split(r.PostForm.Get("assertion"), ".")
			sig, _ := base64.RawURLEncoding.DecodeString(parts[2])
			sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
			if rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, sum[:], sig) != nil {
				w.WriteHeader(400)
				return
			}
			_, _ = w.Write([]byte(`{"access_token":"at-1","expires_in":3600}`))
		case "/v1/projects/p-1/messages:send":
			sends.Add(1)
			if r.Header.Get("Authorization") != "Bearer at-1" {
				w.WriteHeader(401)
				return
			}
			var body map[string]map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			got = body["message"]
			if got["token"] == "gone" {
				w.WriteHeader(404)
				_, _ = w.Write([]byte(`{"error":{"status":"NOT_FOUND","details":[{"errorCode":"UNREGISTERED"}]}}`))
				return
			}
			if got["token"] == "busy" {
				w.WriteHeader(503)
				return
			}
			_, _ = w.Write([]byte(`{"name":"projects/p-1/messages/1"}`))
		}
	}))
	defer srv.Close()
	sa, _ := json.Marshal(ServiceAccount{ProjectID: "p-1", ClientEmail: "a@p-1.test", TokenURI: srv.URL + "/token",
		PrivateKey: string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))})
	file := filepath.Join(t.TempDir(), "sa.json")
	if err := os.WriteFile(file, sa, 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := New(Config{CredentialsFile: file, BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := f.Send(ctx, Message{Token: "ok", Title: "T", Body: "B", Data: map[string]string{"kind": "like"}}); err != nil {
		t.Fatal(err)
	}
	if n := got["notification"].(map[string]any); n["title"] != "T" || got["data"].(map[string]any)["kind"] != "like" {
		t.Fatalf("message %v", got)
	}
	if err := f.Send(ctx, Message{Token: "gone"}); !errors.Is(err, ErrUnregistered) {
		t.Fatalf("gone: %v", err)
	}
	if err := f.Send(ctx, Message{Token: "busy"}); err == nil || errors.Is(err, ErrUnregistered) {
		t.Fatalf("busy: %v", err)
	}
	if tokenCalls.Load() != 1 || sends.Load() != 3 {
		t.Fatalf("token calls %d, sends %d: the access token is not cached", tokenCalls.Load(), sends.Load())
	}
}

func TestNewRejectsBadCredentials(t *testing.T) {
	file := filepath.Join(t.TempDir(), "sa.json")
	_ = os.WriteFile(file, []byte(`{"project_id":"p","client_email":"a@b","token_uri":"https://x/token","private_key":"nope"}`), 0o600)
	if _, err := New(Config{CredentialsFile: file}); err == nil {
		t.Fatal("a file without a key was accepted")
	}
}
