# ADR 0011: Live streaming server (OvenMediaEngine, pending evaluation)

- Status: Open (decisions log D-03). OvenMediaEngine is built in for
  development and phase 1 (ADR 0020); items 1 and 2 below still have to
  pass before production use.
- Tracker: D-03; risk R-03 (scope growth in live)

## Context

The checklist asks for live streams over RTMPS or SRT reaching viewers in
under 5 seconds on LL-HLS. The architecture canvas names OvenMediaEngine
(OME), subject to a load test and a licence review. Live is its own phase
(ADR 0001, Q2).

## What must be decided

1. **Licence:** OME is AGPL-3.0. Confirm with legal that running it
   unmodified as a separate service is acceptable, or budget for a
   commercial licence.
2. **Latency and scale:** a load test on the target hardware: ingest over
   RTMPS and SRT, LL-HLS to the target number of concurrent viewers per
   node, glass-to-glass latency under 5 seconds.
3. **GPU:** transcoding ladder on GPU (risk R-02) or passthrough plus CPU.
4. **Alternatives** to test against the same criteria if OME fails one:
   for example SRS, or NGINX with the RTMP module plus a separate packager.

## Until then

ADR 0020 uses OvenMediaEngine behind two narrow seams (an admission
webhook and a disconnect call), so nothing else in the code depends on
the choice. Recording, moderation and
payments for live (gifts) go through the same modules and the ledger, so
the server can be swapped.
