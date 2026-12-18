// Package telemetry exposes Prometheus metrics for core-api: HTTP traffic
// by route, and platform health read from the database (audit chain,
// ledger balance, outbox backlog). Metrics are served on their own
// listener (LOOP_METRICS_ADDR), never through the public gateway.
package telemetry

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Metrics holds core-api's collectors on a private registry.
type Metrics struct {
	Registry *prometheus.Registry
	requests *prometheus.CounterVec
	duration *prometheus.HistogramVec
	start    prometheus.Histogram
}

// New registers the HTTP and Go runtime collectors.
func New() *Metrics {
	reg := prometheus.NewRegistry()
	m := &Metrics{
		Registry: reg,
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "loop_http_requests_total",
			Help: "HTTP requests handled by core-api, by route pattern, method and status code.",
		}, []string{"route", "method", "code"}),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "loop_http_request_duration_seconds",
			Help:    "Time to serve a request, by route pattern and method.",
			// 0.3 s is the feed latency SLO (ADR 0055).
			Buckets: []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.3, 0.5, 1, 2.5, 5},
		}, []string{"route", "method"}),
		start: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name:    "loop_video_start_seconds",
			Help:    "Time from a video coming on screen to its first frame, as the apps report it with views.",
			Buckets: []float64{0.25, 0.5, 1, 1.5, 2, 3, 5, 10, 30},
		}),
	}
	reg.MustRegister(m.requests, m.duration, m.start,
		collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	return m
}

// ObserveVideoStart records one video start time reported by an app.
func (m *Metrics) ObserveVideoStart(d time.Duration) { m.start.Observe(d.Seconds()) }

type statusWriter struct {
	http.ResponseWriter
	code int
}

func (w *statusWriter) WriteHeader(code int) {
	if w.code == 0 {
		w.code = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.code == 0 {
		w.code = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController flush streamed responses (the
// event stream) through this writer.
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// Middleware records every request. The route label is chi's route
// pattern (for example /v1/videos/{video_id}), never the raw path, so
// IDs do not create new series; unmatched paths are "unmatched".
func (m *Metrics) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w}
		next.ServeHTTP(sw, r)
		route := "unmatched"
		if rc := chi.RouteContext(r.Context()); rc != nil {
			if p := rc.RoutePattern(); p != "" {
				route = p
			}
		}
		code := sw.code
		if code == 0 {
			code = http.StatusOK
		}
		m.requests.WithLabelValues(route, r.Method, strconv.Itoa(code)).Inc()
		m.duration.WithLabelValues(route, r.Method).Observe(time.Since(start).Seconds())
	})
}

// Handler serves /metrics for the private registry.
func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.Registry, promhttp.HandlerOpts{Registry: m.Registry})
}

// Check is one periodic health check whose result is exported as gauges.
type Check struct {
	Name  string                                     // metric suffix, e.g. "audit_chain_intact"
	Help  string                                     // metric help text
	Every time.Duration                              // how often to run it
	Run   func(ctx context.Context) (float64, error) // value to export
}

// Watch runs each check on its schedule until ctx ends, exporting
// loop_<name> with the last value and loop_<name>_last_success_timestamp_seconds.
// A failing check keeps its last value and logs the error, so alerts can
// also fire on a stale timestamp.
func (m *Metrics) Watch(ctx context.Context, checks ...Check) {
	var wg sync.WaitGroup
	for _, c := range checks {
		value := prometheus.NewGauge(prometheus.GaugeOpts{Name: "loop_" + c.Name, Help: c.Help})
		last := prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "loop_" + c.Name + "_last_success_timestamp_seconds",
			Help: "Unix time of the last successful run of the " + c.Name + " check.",
		})
		m.Registry.MustRegister(value, last)
		wg.Add(1)
		go func(c Check) {
			defer wg.Done()
			t := time.NewTicker(c.Every)
			defer t.Stop()
			for {
				run, cancel := context.WithTimeout(ctx, c.Every)
				v, err := c.Run(run)
				cancel()
				if err != nil {
					if ctx.Err() == nil {
						slog.Error("health check failed", "check", c.Name, "err", err)
					}
				} else {
					value.Set(v)
					last.SetToCurrentTime()
				}
				select {
				case <-ctx.Done():
					return
				case <-t.C:
				}
			}
		}(c)
	}
	wg.Wait()
}
