// Command static-server serves a built single-page app (the staff
// portals) from a distroless image: files from LOOP_STATIC_ROOT, index.html
// for client-side routes, /config.json with the app's public settings, and
// strict security headers on every response. It replaces nginx so the
// portal images carry no OS packages.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"time"
)

// Config holds public settings only: URLs and an OIDC client ID.
type Config struct {
	Root          string
	Listen        string
	APIBaseURL    string
	OIDCAuthority string
	OIDCClientID  string
	// Origins the page may call (API, identity provider), space separated.
	ConnectSrc string
	// Origins of published media (HLS playlists, segments, thumbnails) the
	// page may show, space separated; empty for portals without video.
	MediaSrc string
}

func configFromEnv() Config {
	get := func(k, def string) string {
		if v := os.Getenv(k); v != "" {
			return v
		}
		return def
	}
	return Config{
		Root:          get("LOOP_STATIC_ROOT", "/srv"),
		Listen:        get("LOOP_LISTEN", ":8080"),
		APIBaseURL:    get("LOOP_API_BASE_URL", "http://localhost:8080/v1"),
		OIDCAuthority: get("LOOP_OIDC_AUTHORITY", "http://localhost:8080/auth/realms/loop"),
		OIDCClientID:  os.Getenv("LOOP_OIDC_CLIENT_ID"),
		ConnectSrc:    get("LOOP_CONNECT_SRC", "http://localhost:8080"),
		MediaSrc:      os.Getenv("LOOP_MEDIA_SRC"),
	}
}

// origin returns scheme://host of u, or an error.
func origin(u string) (string, error) {
	p, err := url.Parse(u)
	if err != nil || (p.Scheme != "http" && p.Scheme != "https") || p.Host == "" {
		return "", fmt.Errorf("not an http(s) URL: %q", u)
	}
	return p.Scheme + "://" + p.Host, nil
}

// Handler serves the app in files.
func Handler(files fs.FS, c Config) (http.Handler, error) {
	if c.OIDCClientID == "" {
		return nil, errors.New("LOOP_OIDC_CLIENT_ID is required")
	}
	idp, err := origin(c.OIDCAuthority)
	if err != nil {
		return nil, fmt.Errorf("LOOP_OIDC_AUTHORITY: %w", err)
	}
	if _, err := origin(c.APIBaseURL); err != nil {
		return nil, fmt.Errorf("LOOP_API_BASE_URL: %w", err)
	}
	for _, o := range strings.Fields(c.ConnectSrc) {
		if _, err := origin(o); err != nil {
			return nil, fmt.Errorf("LOOP_CONNECT_SRC: %w", err)
		}
	}
	media := strings.Fields(c.MediaSrc)
	for _, o := range media {
		if _, err := origin(o); err != nil {
			return nil, fmt.Errorf("LOOP_MEDIA_SRC: %w", err)
		}
	}
	withMedia := func(base string) string {
		return strings.TrimSpace(base + " " + strings.Join(media, " "))
	}
	if _, err := fs.Stat(files, "index.html"); err != nil {
		return nil, fmt.Errorf("index.html: %w", err)
	}
	cfg, err := json.Marshal(map[string]string{
		"apiBaseUrl": c.APIBaseURL, "oidcAuthority": c.OIDCAuthority, "oidcClientId": c.OIDCClientID,
	})
	if err != nil {
		return nil, err
	}
	csp := strings.Join([]string{
		"default-src 'self'",
		"script-src 'self'",
		"style-src 'self'",
		"style-src-attr 'unsafe-inline'",
		withMedia("img-src 'self' data:"),
		withMedia("media-src 'self' blob:"),
		"font-src 'self'",
		withMedia("connect-src 'self' " + c.ConnectSrc),
		"frame-src " + idp,
		"frame-ancestors 'none'",
		"base-uri 'none'",
		"form-action 'self' " + idp,
		"object-src 'none'",
	}, "; ")
	fileServer := http.FileServerFS(files)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			h.Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		switch r.URL.Path {
		case "/healthz":
			h.Set("Cache-Control", "no-store")
			h.Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = w.Write([]byte("ok\n"))
			return
		case "/config.json":
			h.Set("Cache-Control", "no-store")
			h.Set("Content-Type", "application/json")
			_, _ = w.Write(cfg)
			return
		}
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if st, err := fs.Stat(files, name); name == "" || err != nil || st.IsDir() {
			// Client-side route (or a folder): the app shell. No listings.
			h.Set("Cache-Control", "no-store")
			r2 := r.Clone(r.Context())
			r2.URL.Path = "/"
			fileServer.ServeHTTP(w, r2)
			return
		}
		if strings.HasPrefix(name, "assets/") {
			h.Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			h.Set("Cache-Control", "no-store")
		}
		fileServer.ServeHTTP(w, r)
	}), nil
}

// healthcheck asks the local server for /healthz. Exit 0 when healthy.
func healthcheck(listen string) int {
	_, portText, err := net.SplitHostPort(listen)
	if err != nil {
		return 1
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return 1
	}
	u := url.URL{Scheme: "http", Host: net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), Path: "/healthz"}
	c := &http.Client{Timeout: 2 * time.Second}
	resp, err := c.Get(u.String())
	if err != nil {
		return 1
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}

func main() {
	c := configFromEnv()
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck(c.Listen))
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	h, err := Handler(os.DirFS(c.Root), c)
	if err != nil {
		log.Error("config", "err", err)
		os.Exit(1)
	}
	srv := &http.Server{
		Addr:              c.Listen,
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	log.Info("serving", "root", c.Root, "listen", c.Listen)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("serve", "err", err)
		os.Exit(1)
	}
}
