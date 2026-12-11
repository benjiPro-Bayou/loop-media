# ADR 0027: Dead letters and replay

- Status: Accepted 2026-12-11 (build team, under the product owner's
  standing instruction to decide technical questions)
- Related: ADR 0013 (outbox relay and JetStream consumers), ADR 0015
  (media pipeline), ADR 0025 (logs), project pack checklist (consumers
  are idempotent; failed messages can be seen and replayed)

## Context

Every consumer (notifications, search-indexer, analytics, content-media,
media-worker) is a durable JetStream consumer with at-least-once
delivery. A handler error was retried every 5 seconds, and after 20
deliveries JetStream stopped trying. Nothing recorded that: the event
stayed in the stream for 7 days, but nobody could see it or send it
again, and only the logs showed the failure. Redelivery was tested only
for the media worker and content-media.

## Decision

- **Dead letter on the last try.** When a handler fails on its 20th
  delivery, the consumer publishes a dead letter to
  `loop.deadletter.<consumer>` in the LOOP stream. The dead letter holds
  the consumer, the event subject, the event ID, the body, the last
  error (cut at 2,000 bytes) and the try count. The consumer then
  terminates the message. If publishing the dead letter fails, the
  message is left as it is and the failure stays in the logs.
- **Stored by core-api.** A `dead-letters` consumer writes each one to
  `platform.dead_letters`, one row per consumer and event. If a replay
  fails again, the row reopens and its failure count goes up. The
  `dead-letters` consumer never dead-letters its own failures; it keeps
  retrying them.
- **Replay to one consumer.** Replaying publishes the body to
  `loop.replay.<consumer>.<subject>` with a new `Nats-Msg-Id`, which gets
  past de-duplication. The original event ID goes in `Loop-Event-Id`.
  Every consumer's filter includes its own replay subject, so only the
  consumer that failed sees the event again. Its handler gets the
  original ID, so the usual idempotency keys apply.
- **API and screen.** These are for administrators with step-up MFA,
  checked in the service:
  - `GET /v1/admin/dead-letters` (filter by status and consumer, cursor
    pages);
  - `POST .../{id}/replay`;
  - `POST .../{id}/dismissal`.

  A resolved dead letter returns 422 `dead-letter-resolved`. Both
  actions are audited (`dead_letter.replayed`,
  `dead_letter.dismissed`). The admin portal shows **Dead letters** under
  Platform, with the error, the event body, and Replay and Dismiss
  buttons.
- **NATS permissions.** media-worker may also publish to
  `loop.deadletter.media-worker`, and nothing more. Replays reach it
  through its existing consumer.

## Consequences

- A failure that outlasts the retries is visible and can be replayed
  once its cause is fixed, without shell access to NATS.
- Covered by:
  - unit tests for delivery parsing;
  - the integration test `TestDeadLettersReplayAndDismiss`: a test
    consumer with 2 tries, a replay that succeeds, a replay that fails
    again and reopens the row, dismiss, audit, and 403 and 404 checks;
  - `TestConsumersIgnoreRedeliveredEvents`, which replays handled events
    to notifications, analytics and search-indexer and checks that
    nothing is doubled;
  - the contract test;
  - admin e2e `dead-letters.spec.ts`, with responsive and axe checks.
- Dead letters are kept until someone resolves them. Bodies can hold
  user IDs and captions, so only administrators see them.

## Open questions

- OQ-DL1: Should open dead letters raise an alert (for example, any open
  for 15 minutes), once alert routing exists (OQ-I1)?
- OQ-DL2: How long to keep resolved dead letters (proposed: 90 days,
  like notifications).
