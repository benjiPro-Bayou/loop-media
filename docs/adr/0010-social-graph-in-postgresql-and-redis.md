# ADR 0010: Social graph in PostgreSQL and Redis, not Neo4j

- Status: Proposed (decisions log D-02). Not yet built: no follow graph
  exists. Decide before the follow and "following" feed work starts.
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

The product owner to accept or reject when the follow feature is planned.
