package search

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// Client is a minimal OpenSearch REST client: the few calls search needs,
// over HTTPS with basic auth in production.
type Client struct {
	base       string
	user, pass string
	http       *http.Client
}

// ClientConfig configures Client. User and CAFile are optional (the
// development stack runs OpenSearch without its security plugin on the
// private network, like PostgreSQL; ADR 0006).
type ClientConfig struct {
	URL      string // e.g. https://opensearch.data.svc:9200
	User     string
	Password string
	CAFile   string
}

// NewClient returns a client for cfg.
func NewClient(cfg ClientConfig) (*Client, error) {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	if cfg.CAFile != "" {
		pem, err := os.ReadFile(cfg.CAFile)
		if err != nil {
			return nil, err
		}
		tr.TLSClientConfig.RootCAs = x509.NewCertPool()
		if !tr.TLSClientConfig.RootCAs.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("search: no certificates in %s", cfg.CAFile)
		}
	}
	return &Client{base: strings.TrimRight(cfg.URL, "/"), user: cfg.User, pass: cfg.Password,
		http: &http.Client{Transport: tr, Timeout: 5 * time.Second}}, nil
}

// do sends body as JSON and decodes a 2xx response into out. ok lists
// extra statuses that are not errors (for example 404 on delete).
func (c *Client) do(ctx context.Context, method, path string, body, out any, ok ...int) (int, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rd)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.user != "" {
		req.SetBasicAuth(c.user, c.pass)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if res.StatusCode >= 300 {
		for _, s := range ok {
			if res.StatusCode == s {
				return res.StatusCode, nil
			}
		}
		return res.StatusCode, fmt.Errorf("opensearch %s %s: %d %.300s", method, path, res.StatusCode, raw)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return res.StatusCode, err
		}
	}
	return res.StatusCode, nil
}

// Health returns the cluster status (green, yellow or red), for the admin
// health panel.
func (c *Client) Health(ctx context.Context) (string, error) {
	var out struct {
		Status string `json:"status"`
	}
	_, err := c.do(ctx, http.MethodGet, "/_cluster/health", nil, &out)
	return out.Status, err
}
