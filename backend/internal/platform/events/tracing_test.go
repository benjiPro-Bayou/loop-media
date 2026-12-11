package events

import (
	"context"
	"testing"

	"github.com/nats-io/nats.go"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestTraceCrossesEvents(t *testing.T) {
	rec := tracetest.NewSpanRecorder()
	prev := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec)))
	t.Cleanup(func() { otel.SetTracerProvider(prev) })

	if traceparent(context.Background()) != "" {
		t.Fatal("traceparent without a span")
	}
	ctx, parent := otel.Tracer("test").Start(context.Background(), "request")
	h := nats.Header{}
	InjectTrace(ctx, h)
	parent.End()
	if h.Get(TraceHeader) == "" || h.Get(TraceHeader) != traceparent(ctx) {
		t.Fatalf("header %q", h.Get(TraceHeader))
	}
	_, span := consumeSpan(context.Background(), h, "search-indexer", "video.published")
	endSpan(span, nil)
	ended := rec.Ended()
	got := ended[len(ended)-1]
	if got.Name() != "consume video.published" || got.Parent().SpanID() != parent.SpanContext().SpanID() ||
		got.SpanContext().TraceID() != parent.SpanContext().TraceID() {
		t.Fatalf("consumer span %q parent %v", got.Name(), got.Parent())
	}
}
