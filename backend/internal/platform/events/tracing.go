package events

import (
	"context"

	"github.com/nats-io/nats.go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

// TraceHeader is the W3C trace context header carried on events (ADR 0028).
const TraceHeader = "traceparent"

// traceparent returns ctx's W3C traceparent, or "" without a sampled span.
func traceparent(ctx context.Context) string {
	c := propagation.MapCarrier{}
	propagation.TraceContext{}.Inject(ctx, c)
	if v := c[TraceHeader]; len(v) <= 100 {
		return v
	}
	return ""
}

// InjectTrace copies ctx's trace context into a message's headers.
func InjectTrace(ctx context.Context, h nats.Header) {
	if tp := traceparent(ctx); tp != "" {
		h.Set(TraceHeader, tp)
	}
}

// consumeSpan continues the trace of a delivered event, if it has one, in
// a consumer span named after the event subject.
func consumeSpan(ctx context.Context, h nats.Header, durable, subject string) (context.Context, trace.Span) {
	ctx = propagation.TraceContext{}.Extract(ctx, natsCarrier(h))
	return otel.Tracer("loop/events").Start(ctx, "consume "+subject, trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(attribute.String("messaging.system", "nats"), attribute.String("messaging.consumer.group.name", durable),
			attribute.String("messaging.destination.name", SubjectPrefix+subject)))
}

func endSpan(span trace.Span, err error) {
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "handler failed")
	}
	span.End()
}

// natsCarrier reads trace headers as written: NATS keeps header keys as
// given, unlike net/http's canonical form.
type natsCarrier nats.Header

func (c natsCarrier) Get(k string) string { return nats.Header(c).Get(k) }
func (c natsCarrier) Set(k, v string)     { nats.Header(c).Set(k, v) }
func (c natsCarrier) Keys() []string {
	ks := make([]string, 0, len(c))
	for k := range c {
		ks = append(ks, k)
	}
	return ks
}
