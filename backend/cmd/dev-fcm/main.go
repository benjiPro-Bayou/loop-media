// Command dev-fcm is a development stand-in for Firebase Cloud Messaging
// (ADR 0031): the OAuth token endpoint of a Google service account and the
// FCM HTTP v1 send endpoint. It checks the RS256 assertion against the test
// service account's certificate (from the development Vault), keeps sent
// messages in memory for tests, and delivers nothing. Tokens starting with
// "unregistered-" get FCM's UNREGISTERED error. It is built only into the
// loop/dev-fcm image and is never part of a deployment.
//
//	LOOP_FCM_FAKE_CERT_FILE=/run/secrets/cert.pem dev-fcm   # listens on :4004
package main

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type message struct {
	Project string            `json:"project"`
	Token   string            `json:"token"`
	Title   string            `json:"title"`
	Body    string            `json:"body"`
	Data    map[string]string `json:"data"`
	At      time.Time         `json:"at"`
}

type server struct {
	key    *rsa.PublicKey
	mu     sync.Mutex
	tokens map[string]time.Time
	sent   []message
}

func main() {
	if err := run(); err != nil {
		slog.Error("dev-fcm", "err", err)
		os.Exit(1)
	}
}

func run() error {
	raw, err := os.ReadFile(filepath.Clean(os.Getenv("LOOP_FCM_FAKE_CERT_FILE"))) // #nosec G703 G304 -- path from the operator, not a request
	if err != nil {
		return err
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return errors.New("no certificate")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return err
	}
	key, ok := cert.PublicKey.(*rsa.PublicKey)
	if !ok {
		return errors.New("certificate key is not RSA")
	}
	s := &server{key: key, tokens: map[string]time.Time{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("POST /token", s.token)
	mux.HandleFunc("POST /v1/projects/{project}/messages:send", s.send)
	mux.HandleFunc("GET /messages", s.list)
	srv := &http.Server{Addr: ":4004", Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	slog.Info("dev-fcm listening", "addr", srv.Addr)
	return srv.ListenAndServe()
}

func (s *server) token(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil || r.PostForm.Get("grant_type") != "urn:ietf:params:oauth:grant-type:jwt-bearer" {
		http.Error(w, `{"error":"unsupported_grant_type"}`, http.StatusBadRequest)
		return
	}
	if err := s.verify(r.PostForm.Get("assertion")); err != nil {
		slog.Warn("assertion refused", "err", err)
		http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
		return
	}
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	tok := "dev-" + hex.EncodeToString(b)
	s.mu.Lock()
	s.tokens[tok] = time.Now().Add(time.Hour)
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"access_token": tok, "expires_in": 3600, "token_type": "Bearer"})
}

func (s *server) verify(jwt string) error {
	parts := strings.Split(jwt, ".")
	if len(parts) != 3 {
		return errors.New("not a JWT")
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return err
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(s.key, crypto.SHA256, sum[:], sig); err != nil {
		return err
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return err
	}
	var c struct {
		Scope string `json:"scope"`
		Exp   int64  `json:"exp"`
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		return err
	}
	if c.Scope != "https://www.googleapis.com/auth/firebase.messaging" || time.Now().Unix() > c.Exp {
		return errors.New("wrong scope or expired")
	}
	return nil
}

func (s *server) send(w http.ResponseWriter, r *http.Request) {
	tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	s.mu.Lock()
	exp, ok := s.tokens[tok]
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if !ok || time.Now().After(exp) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":{"code":401,"status":"UNAUTHENTICATED"}}`)
		return
	}
	var in struct {
		Message struct {
			Token        string                       `json:"token"`
			Notification struct{ Title, Body string } `json:"notification"`
			Data         map[string]string            `json:"data"`
		} `json:"message"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&in); err != nil || in.Message.Token == "" {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error":{"code":400,"status":"INVALID_ARGUMENT"}}`)
		return
	}
	if strings.HasPrefix(in.Message.Token, "unregistered-") {
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"error":{"code":404,"status":"NOT_FOUND","details":[{"@type":"type.googleapis.com/google.firebase.fcm.v1.FcmError","errorCode":"UNREGISTERED"}]}}`)
		return
	}
	m := message{Project: r.PathValue("project"), Token: in.Message.Token, Title: in.Message.Notification.Title,
		Body: in.Message.Notification.Body, Data: in.Message.Data, At: time.Now().UTC()}
	s.mu.Lock()
	s.sent = append(s.sent, m)
	if len(s.sent) > 1000 {
		s.sent = s.sent[len(s.sent)-1000:]
	}
	n := len(s.sent)
	s.mu.Unlock()
	_ = json.NewEncoder(w).Encode(map[string]string{"name": "projects/" + m.Project + "/messages/" + strconv.Itoa(n)})
}

func (s *server) list(w http.ResponseWriter, r *http.Request) {
	want := r.URL.Query().Get("token")
	s.mu.Lock()
	out := []message{}
	for _, m := range s.sent {
		if want == "" || m.Token == want {
			out = append(out, m)
		}
	}
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}
