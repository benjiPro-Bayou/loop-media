# ADR 0013: Outbox relay, in-app notifications and direct messages

- Status: Accepted 2026-12-09 (build team, under the product owner's
  standing instruction to decide technical questions)
- Related: ADR 0009 (NATS JetStream with a transactional outbox), ADR 0012

## Context

Modules have written events to `platform.outbox` since Gate C, but nothing
published them. The app's Inbox needs activity (who followed, liked or
commented) and direct messages.

## Decision

- **Outbox relay inside core-api.** A loop claims unsent rows with
  `FOR UPDATE SKIP LOCKED`, publishes each to JetStream stream `LOOP` as
  `loop.<subject>` with the row ID as `Nats-Msg-Id`, then marks them sent
  in the same transaction. Several replicas can run it. A crash between
  publish and commit resends the row and JetStream drops the duplicate
  (10-minute window). Order is kept per batch: the relay stops at the
  first failed publish. The stream keeps events for 7 days.
- **Consumers are durable JetStream consumers with explicit acks**, at
  least once; handlers are idempotent. The first is `notifications`,
  in-process in core-api (modular monolith, ADR 0001). It can move to
  `cmd/notification-svc` without contract changes.
- **Notifications module** (`notifications` schema): one row per event,
  keyed by the event's outbox ID, so redelivery cannot notify twice.
  Kinds: follow, like, comment, report outcome. Nobody is notified of
  their own action. Read state is "mark all read".
- **Messages module** (`messages` schema): one-to-one conversations, one
  row per pair, members only (others get 404, so a conversation's
  existence is not revealed). Blocking either way stops new conversations
  and new messages. Messages are 1 to 1000 characters. `message.sent`
  carries IDs, never the text.
- **Message requests** (OQ-N3 default, 2026-12-11; migration messages
  00002). `messages.acceptances` records which member has accepted a
  conversation. Opening it, sending in it, or `PUT
  /conversations/{id}/acceptance` accepts it; a message from someone the
  recipient follows accepts it for the recipient. `GET /conversations`
  lists accepted conversations; `?requests=true` lists the rest, and each
  conversation carries `request`. Reading a request does not accept it.
  Conversations from before this change were accepted for both members.
- **NATS over TLS** in the development stack too, with a certificate from
  Vault's internal CA, like Redis. core-api reads its NATS password and
  the CA from files.

## Consequences

- The apps poll for new messages and activity until the realtime gateway
  (WebSocket) and push notifications exist.
- Notifications are not filtered by blocks after the fact: a block removes
  follows, but likes and comments made before it stay in the activity.

## Open questions

- OQ-N1 (answered 2026-12-11 by ADR 0031: FCM, server key in Vault): Push notifications (FCM/APNs) need provider accounts and keys,
  which the brief does not cover. Which providers, and who owns them?
- OQ-N2: Retention for direct messages and notifications. Applied default
  (2026-12-11): notifications are deleted after 90 days by core-api's
  hourly retention job (`notifications.Purge`); direct messages are kept
  until the account is deleted.
- OQ-N3: Can users message anyone, or only people who follow them back
  (message requests)? Default applied: anyone not blocked can write, and a
  message from someone you don't follow lands in Requests until you accept
  or reply (see Decision).
