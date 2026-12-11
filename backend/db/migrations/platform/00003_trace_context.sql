-- +goose Up
-- Tracing (ADR 0028): the W3C traceparent of the request that wrote the
-- event, so the relay can pass it on and consumers continue the trace.
ALTER TABLE platform.outbox
    ADD COLUMN trace_context text NOT NULL DEFAULT '' CHECK (char_length(trace_context) <= 100);

-- +goose Down
ALTER TABLE platform.outbox DROP COLUMN trace_context;
