# ADR 0054: Child-safety hash matching and hotline cases

- Status: Accepted
- Date: 2026-12-18
- Builds on: ADR 0015 (media pipeline), ADR 0022 (account enforcement)
- Decision D6 of the implementation plan, accepted by Sol on 18 Dec 2026

## Context

Before launch, every upload must be checked against known child sexual
abuse material (CSAM), and real matches reported to a hotline. PhotoDNA
is licensed per platform by Microsoft. PDQ (Meta, open source) is the
other format the hotlines (NCMEC, IWF) and industry hash-sharing use, and
it can run inside Loop with no outside service.

## Decision

1. **PDQ in Go** (`internal/safety`), a port of the reference hasher
   (Jarosz filter, 64x64 decimation, 16x16 DCT, Torben median). It
   matches the reference bit for bit on the test images
   (`testdata/ref.json` from the C++ hasher via `pip pdqhash`).
2. **Hash list file** (`LOOP_HASH_LIST_FILE` on the media worker): one hash
   per line, `pdq <64 hex> <source>` or `md5 <32 hex> <source>`. It comes
   from the hotlines under agreement, lives in Vault
   (`kv/loop/media-worker/hash-list`, Helm `mediaWorker.hashList`) and is
   never in the repository. A PDQ distance of 31 or less is a match
   (ThreatExchange's recommendation); frames with PDQ quality under 50 are
   skipped.
3. **The media worker checks before anything is published**: the MD5 of
   the uploaded file right after the malware scan, then PDQ of one frame a
   second (up to 120, long side 512 px) before edits change the picture.
   A match is rejected as `blocked`, the original moves to restricted
   storage under `evidence/` (the 30-day expiry rule now covers only
   `videos/`, so evidence is kept until deleted on legal advice), and the creator is told only "can't be published
   because it breaks Loop's rules".
4. **Moderation opens a case and suspends the creator.** content writes
   `safety.matched`; the moderation consumer stores a
   `moderation.safety_cases` row (once per video) and suspends the account
   until a moderator acts (banned accounts stay banned), audited as
   automatic.
5. **Hotline reporting is recorded, not automated.** Admin portal
   "Child safety" lists cases without showing media; a moderator with
   step-up MFA records the hotline and its report number, or dismisses a
   false match with a note. Both are audited. Filing (NCMEC CyberTipline,
   IWF, or Ethiopia's authority) stays a human step until an API agreement
   exists.

## Consequences

- No list file means no matching; the worker logs a warning at start.
  Production must set `mediaWorker.hashList: true`.
- The list is scanned linearly: fine for hundreds of thousands of hashes;
  a multi-index hash table is needed beyond a few million (OQ-CS3).
- Evidence is kept indefinitely until OQ-CS2 sets a period.

## Open questions

- OQ-CS1: which hotline and legal contact for Ethiopia, and the NCMEC or
  IWF membership that gives Loop the lists.
- OQ-CS2: evidence retention period in restricted storage.
- OQ-CS3: PhotoDNA as well (licence) and an index for very large lists.
- OQ-CS4: match LIVE streams (sampled frames) and profile photos too.
