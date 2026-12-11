package telemetry

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

func recorder(t *testing.T) *tracetest.SpanRecorder {
	t.Helper()
	rec := tracetest.NewSpanRecorder()
	prev := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec)))
	otel.SetTextMapPropagator(propagation.TraceContext{})
	t.Cleanup(func() { otel.SetTracerProvider(prev) })
	return rec
}

func TestTraceMiddlewareNamesSpanByRoute(t *testing.T) {
	rec := recorder(t)
	var logged bytes.Buffer
	log := slog.New(TraceLogHandler{Handler: slog.NewJSONHandler(&logged, nil)})
	r := chi.NewRouter()
	r.Use(TraceMiddleware)
	r.Get("/v1/videos/{video_id}", func(w http.ResponseWriter, req *http.Request) {
		log.InfoContext(req.Context(), "served")
		w.WriteHeader(http.StatusNoContent)
	})
	req := httptest.NewRequest(http.MethodGet, "/v1/videos/0b6f0d8e-6c1e-4d0e-9e43-5a1c2c1f3b11", nil)
	// An incoming traceparent is continued.
	req.Header.Set("traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	r.ServeHTTP(httptest.NewRecorder(), req)

	spans := rec.Ended()
	if len(spans) != 1 {
		t.Fatalf("spans = %d", len(spans))
	}
	s := spans[0]
	if s.Name() != "GET /v1/videos/{video_id}" || s.SpanKind() != trace.SpanKindServer {
		t.Fatalf("span %q kind %v", s.Name(), s.SpanKind())
	}
	if got := s.SpanContext().TraceID().String(); got != "4bf92f3577b34da6a3ce929d0e0e4736" {
		t.Fatalf("trace id %s", got)
	}
	if !strings.Contains(logged.String(), `"trace_id":"4bf92f3577b34da6a3ce929d0e0e4736"`) {
		t.Fatalf("log line without trace id: %s", logged.String())
	}
}

func TestTraceLogHandlerWithoutSpan(t *testing.T) {
	var logged bytes.Buffer
	slog.New(TraceLogHandler{Handler: slog.NewJSONHandler(&logged, nil)}).With("k", "v").InfoContext(context.Background(), "x")
	if strings.Contains(logged.String(), "trace_id") || !strings.Contains(logged.String(), `"k":"v"`) {
		t.Fatalf("log line: %s", logged.String())
	}
}

func TestSetupTracingOffWithoutEndpoint(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "")
	stop, err := SetupTracing(context.Background(), "test")
	if err != nil || stop(context.Background()) != nil {
		t.Fatal(err)
	}
}
