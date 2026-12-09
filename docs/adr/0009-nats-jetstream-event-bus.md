# ADR 0009: NATS JetStream as the event bus, fed by a transactional outbox

- Status: Accepted (decisions log D-01; stack named in the brief; in use
  since Gate C)
- Tracker: D-01

## Context

Modules must tell each other about changes (a video uploaded, a comment
created, a payout approved) without reading each other's tables, and later
services (feed, media worker, notifications, search indexer) must react to
the same events. The brief names NATS JetStream with the transactional
outbox pattern. Kafka was the alternative in the architecture canvas.

## Decision

- **Bus:** NATS JetStream. It is one small binary, runs well on premises,
  supports durable streams, consumer acknowledgements and per-message
  de-duplication (`Nats-Msg-Id`), which is all Loop needs at first-release
  volumes. Kafka's strengths (very long retention, very high partitioned
  throughput) are not needed yet and cost more to operate.
- **Outbox:** a module never publishes directly. It writes the event to
  `platform.outbox` inside the same database transaction as the business
  change (`events.Write`). A relay publishes unsent rows after commit,
  using the row ID as `Nats-Msg-Id`, then marks them sent. An event exists
  if and only if the change committed.
- **Subjects:** `<entity>.<past-tense verb>` (`video.uploaded`,
  `comment.created`, `payout.requested`, `payout.approved`). Payloads carry
  IDs and the fields consumers need, never full personal data.
- **Consumers** must be idempotent: the relay can publish a row twice if it
  crashes between publish and marking it sent.

## Consequences

- Today the outbox is written and tested (events commit and roll back with
  the business write), but the relay and consumers are not built; NATS runs
  in the stack with nothing publishing to it. Checklist items "outbox ...
  tested by stopping the relay mid-flight" and "consumers are idempotent"
  stay open until they are.
- When the relay is built, record stream names, retention and replicas
  here, and add `OutboxBacklogGrowing` alerts (see `docs/runbooks`).
- Revisit if sustained event volume or retention needs exceed what a
  three-node JetStream cluster handles comfortably.
