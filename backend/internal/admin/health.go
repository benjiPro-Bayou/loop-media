package admin

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// System health for the admin Overview (ADR 0043): firing and pending
// alerts from Prometheus as incidents, Prometheus scrape targets, and
// core-api's own checks of the services it depends on.

// Component statuses.
const (
	StatusUp       = "up"
	StatusDegraded = "degraded"
	StatusDown     = "down"
)

// Incident is one alert that is firing or about to (pending).
type Incident struct {
	Name     string
	Severity string
	State    string // firing or pending
	Summary  string
	Runbook  string
	Since    time.Time
}

// Component is one part of the platform and how it is doing.
type Component struct {
	Name      string
	Status    string
	Detail    string
	LatencyMS int64
}

// Health is the whole picture at one moment.
type Health struct {
	CheckedAt  time.Time
	Components []Component
	Incidents  []Incident
	// Monitoring says whether Prometheus answered; without it there are no
	// incidents or scrape targets, only core-api's own checks.
	Monitoring bool
}

// Probe checks one dependency. It returns a short detail, and degraded
// true when the part works but needs attention.
type Probe struct {
	Name  string
	Check func(ctx context.Context) (detail string, degraded bool, err error)
}

// HealthChecker is the admin API. Admin or moderator role.
type HealthChecker interface {
	Health(ctx context.Context) (Health, error)
}

// PrometheusConfig points at Prometheus's HTTP API; an empty URL leaves
// incidents out.
type PrometheusConfig struct {
	URL    string
	CAFile string
}

// probeTimeout bounds each check; cacheFor spares the dependencies when
// many staff watch the Overview.
const (
	probeTimeout = 2 * time.Second
	cacheFor     = 10 * time.Second
)

// NewHealth returns the checker.
func NewHealth(cfg PrometheusConfig, probes []Probe) (HealthChecker, error) {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	if cfg.CAFile != "" {
		pem, err := os.ReadFile(cfg.CAFile)
		if err != nil {
			return nil, err
		}
		tr.TLSClientConfig.RootCAs = x509.NewCertPool()
		if !tr.TLSClientConfig.RootCAs.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("health: no certificates in %s", cfg.CAFile)
		}
	}
	return &health{prom: strings.TrimRight(cfg.URL, "/"), probes: probes, http: &http.Client{Transport: tr, Timeout: probeTimeout}}, nil
}

type health struct {
	prom   string
	probes []Probe
	http   *http.Client

	mu     sync.Mutex
	cached *Health
}

func (h *health) Health(ctx context.Context) (Health, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return Health{}, err
	}
	if !p.HasRole(authz.RoleAdmin) && !p.HasRole(authz.RoleModerator) {
		return Health{}, httpx.Forbidden("requires the admin or moderator role")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.cached != nil && time.Since(h.cached.CheckedAt) < cacheFor {
		return *h.cached, nil
	}
	out := h.check(context.WithoutCancel(ctx))
	h.cached = &out
	return out, nil
}

func (h *health) check(ctx context.Context) Health {
	out := Health{CheckedAt: time.Now().UTC(), Components: make([]Component, len(h.probes)), Incidents: []Incident{}}
	var wg sync.WaitGroup
	for i, pr := range h.probes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out.Components[i] = runProbe(ctx, pr)
		}()
	}
	var targets []Component
	if h.prom != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			inc, errA := h.alerts(ctx)
			tg, errT := h.targets(ctx)
			if errA == nil && errT == nil {
				out.Incidents, targets, out.Monitoring = inc, tg, true
			}
		}()
	}
	wg.Wait()
	out.Components = append(out.Components, targets...)
	return out
}

func runProbe(ctx context.Context, pr Probe) (c Component) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	start := time.Now()
	c.Name = pr.Name
	defer func() {
		if r := recover(); r != nil {
			c.Status, c.Detail = StatusDown, "check failed"
		}
	}()
	detail, degraded, err := pr.Check(ctx)
	c.LatencyMS = time.Since(start).Milliseconds()
	switch {
	case err != nil:
		c.Status, c.Detail = StatusDown, clipDetail(err.Error())
	case degraded:
		c.Status, c.Detail = StatusDegraded, detail
	default:
		c.Status, c.Detail = StatusUp, detail
	}
	return c
}

// clipDetail keeps text short; it is for staff, not a stack trace.
func clipDetail(s string) string {
	if r := []rune(s); len(r) > 160 {
		return string(r[:159]) + "…"
	}
	return s
}

func firstOf(s ...string) string {
	for _, v := range s {
		if v != "" {
			return v
		}
	}
	return ""
}

func (h *health) get(ctx context.Context, path string, q url.Values, out any) error {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	u := h.prom + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	res, err := h.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxBody))
	if err != nil {
		return err
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("prometheus %s: %d", path, res.StatusCode)
	}
	return json.Unmarshal(raw, out)
}

func (h *health) alerts(ctx context.Context) ([]Incident, error) {
	var body struct {
		Data struct {
			Alerts []struct {
				Labels      map[string]string `json:"labels"`
				Annotations map[string]string `json:"annotations"`
				State       string            `json:"state"`
				ActiveAt    time.Time         `json:"activeAt"`
			} `json:"alerts"`
		} `json:"data"`
	}
	if err := h.get(ctx, "/api/v1/alerts", nil, &body); err != nil {
		return nil, err
	}
	out := []Incident{}
	for _, a := range body.Data.Alerts {
		if a.State != "firing" && a.State != "pending" {
			continue
		}
		out = append(out, Incident{Name: a.Labels["alertname"], Severity: a.Labels["severity"], State: a.State,
			Summary: clipDetail(a.Annotations["summary"]), Runbook: firstOf(a.Annotations["runbook"], a.Annotations["runbook_url"]), Since: a.ActiveAt.UTC()})
	}
	// Firing first, then the oldest.
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].State != out[j].State {
			return out[i].State == "firing"
		}
		return out[i].Since.Before(out[j].Since)
	})
	return out, nil
}

func (h *health) targets(ctx context.Context) ([]Component, error) {
	var body struct {
		Data struct {
			ActiveTargets []struct {
				Labels     map[string]string `json:"labels"`
				Health     string            `json:"health"`
				LastError  string            `json:"lastError"`
				LastScrape float64           `json:"lastScrapeDuration"`
			} `json:"activeTargets"`
		} `json:"data"`
	}
	if err := h.get(ctx, "/api/v1/targets", url.Values{"state": {"active"}}, &body); err != nil {
		return nil, err
	}
	out := []Component{}
	for _, t := range body.Data.ActiveTargets {
		c := Component{Name: "metrics: " + t.Labels["job"], Status: StatusUp, LatencyMS: int64(t.LastScrape * 1000), Detail: "scraped"}
		switch t.Health {
		case "up":
		case "down":
			c.Status, c.Detail = StatusDown, clipDetail(t.LastError)
		default:
			c.Status, c.Detail = StatusDegraded, "not scraped yet"
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}
