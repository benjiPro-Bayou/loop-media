# ADR 0065: The Following feed

- Status: Accepted
- Date: 2026-12-22
- Builds on: ADR 0045 (audiences), ADR 0056 (For You ranking)

## Context

The phone's Following tab only picked followed accounts out of the For You
videos it had already loaded, so it was often empty. The web had no such tab.

## Decision

`GET /feed/following` lists the videos of everyone the caller follows,
newest first, in cursor pages. It is not ranked and has no sponsored
videos. Videos for friends are included when both follow each other. The
caller's muted keywords apply. Phone and web show it as a tab, and start
over each time the tab is opened.

## Open questions

None.
