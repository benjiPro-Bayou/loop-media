package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func testHandler(t *testing.T) http.Handler {
	t.Helper()
	files := fstest.MapFS{
		"index.html":       {Data: []byte("<!doctype html><title>app</title>")},
		"assets/app-1.js":  {Data: []byte("console.log(1)")},
		"assets/sub/x.css": {Data: []byte("body{}")},
	}
	h, err := Handler(files, Config{
		APIBaseURL: "http://localhost:8080/v1", OIDCAuthority: "http://localhost:8080/auth/realms/loop",
		OIDCClientID: "admin-portal", ConnectSrc: "http://localhost:8080",
	})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func get(h http.Handler, method, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

func TestServesFilesAppShellAndConfig(t *testing.T) {
	h := testHandler(t)
	if r := get(h, "GET", "/assets/app-1.js"); r.Code != 200 || r.Body.String() != "console.log(1)" || !strings.Contains(r.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("asset: %d %q %q", r.Code, r.Body, r.Header().Get("Cache-Control"))
	}
	for _, p := range []string{"/", "/connectors/123", "/assets/", "/assets/sub", "/../../etc/passwd"} {
		r := get(h, "GET", p)
		if r.Code != 200 || !strings.Contains(r.Body.String(), "<title>app</title>") || r.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: %d %q", p, r.Code, r.Body)
		}
	}
	r := get(h, "GET", "/config.json")
	var c map[string]string
	if err := json.Unmarshal(r.Body.Bytes(), &c); err != nil || c["oidcClientId"] != "admin-portal" || len(c) != 3 {
		t.Fatalf("config: %v %v", c, err)
	}
	if r := get(h, "GET", "/healthz"); r.Code != 200 {
		t.Fatalf("healthz %d", r.Code)
	}
}

func TestSecurityHeadersAndMethods(t *testing.T) {
	h := testHandler(t)
	r := get(h, "GET", "/")
	csp := r.Header().Get("Content-Security-Policy")
	for _, want := range []string{"script-src 'self';", "frame-ancestors 'none'", "connect-src 'self' http://localhost:8080", "form-action 'self' http://localhost:8080"} {
		if !strings.Contains(csp, want) {
			t.Errorf("CSP %q lacks %q", csp, want)
		}
	}
	if r.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Error("nosniff missing")
	}
	if r := get(h, "POST", "/"); r.Code != 405 || r.Header().Get("Allow") != "GET, HEAD" {
		t.Fatalf("POST: %d", r.Code)
	}
}

func TestRejectsBadConfig(t *testing.T) {
	files := fstest.MapFS{"index.html": {Data: []byte("x")}}
	ok := Config{APIBaseURL: "http://a/v1", OIDCAuthority: "http://a/auth", OIDCClientID: "c", ConnectSrc: "http://a"}
	bad := []func(c *Config){
		func(c *Config) { c.OIDCClientID = "" },
		func(c *Config) { c.OIDCAuthority = "javascript:alert(1)" },
		func(c *Config) { c.ConnectSrc = "http://a 'unsafe-inline'" },
		func(c *Config) { c.APIBaseURL = "ftp://a" },
		func(c *Config) { c.MediaSrc = "https://m.example *" },
	}
	for i, mutate := range bad {
		c := ok
		mutate(&c)
		if _, err := Handler(files, c); err == nil {
			t.Errorf("case %d accepted", i)
		}
	}
	if _, err := Handler(fstest.MapFS{}, ok); err == nil {
		t.Error("missing index.html accepted")
	}
}

func TestMediaOriginsJoinImageMediaAndConnectSources(t *testing.T) {
	files := fstest.MapFS{"index.html": {Data: []byte("x")}}
	h, err := Handler(files, Config{APIBaseURL: "http://a/v1", OIDCAuthority: "http://a/auth", OIDCClientID: "c", ConnectSrc: "http://a", MediaSrc: "https://m.example"})
	if err != nil {
		t.Fatal(err)
	}
	csp := get(h, "GET", "/").Header().Get("Content-Security-Policy")
	for _, want := range []string{"img-src 'self' data: https://m.example;", "media-src 'self' blob: https://m.example;", "connect-src 'self' http://a https://m.example;"} {
		if !strings.Contains(csp, want) {
			t.Errorf("CSP %q lacks %q", csp, want)
		}
	}
}
