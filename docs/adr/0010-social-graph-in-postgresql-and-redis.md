# ADR 0010: Social graph in PostgreSQL and Redis, not Neo4j

- Status: Accepted 2026-12-09 by the build team, under the product
  owner's standing instruction to decide technical questions (decisions
  log D-02). Built in the moderation and social sprint (ADR 0012).
  Counts are computed in PostgreSQL for now; the Redis cache is added
  when load tests show it is needed.
- Tracker: D-02

## Context

Follows, blocks and "who to follow" need a graph. The architecture canvas
lists PostgreSQL with Redis caching, with Neo4j as the alternative.

## Proposal

- Store edges in PostgreSQL in the `social` schema (`follows(follower_id,
  followee_id, created_at)`, with both directions indexed). Counts and the
  hot "following" lists live in Redis, rebuilt from PostgreSQL.
- Graph queries beyond one or two hops (recommendations) are computed in
  batch, not online.
- One fewer database to run, back up and secure; the ledger, audit and
  module rules already apply to PostgreSQL.

## Consequences if accepted

- Simple, well-understood operations and backups.
- Multi-hop online queries are slow; recommendations need a batch job.
- Revisit if recommendation quality needs online multi-hop traversal.

## Open

None. Revisit only if recommendations need online multi-hop traversal.
