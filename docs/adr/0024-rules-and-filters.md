# ADR 0024: Automated rules and filters

- Status: Accepted 2026-12-10 (build team, under the product owner's
  standing instruction to decide technical questions)
- Related: ADR 0012 (reports and moderation), ADR 0022 (account
  enforcement), ADR 0023 (appeals), design screen Admin 05 Rules & filters

## Context

Every check on user text so far needed a person to report it first. The
admin design's Rules & filters screen (05) has five tabs: automated rules,
keyword lists, hash match (CSAM / TVEC), rate limits and blocked domains.
It also has a "Test a rule" box and shows each rule's hits in the last 24
hours and its false-positive rate.

## Decision

- **Rules live in the `moderation` schema.**
  - `keyword_lists`: a code such as `KW-SCAM-EN`, a name, and up to 5,000
    terms of up to 100 characters each.
  - `rules`: a code (`RL-0001`, from a sequence), a name, on or off, a
    kind, the surfaces it covers and an action.
    - `keyword` rules match a keyword list.
    - `link` rules match links to a blocked domain or any of its
      subdomains.
    - Surfaces are video captions, comments and direct messages.
  - `blocked_domains`: a domain and a reason.
  - `rule_hits`: one row per match, kept for 90 days.
- **Matching.**
  - Text is lower-cased and runs of white space are collapsed.
  - A term matches anywhere in the text, and `*` stands for up to 40
    characters.
  - Each list compiles to one Go RE2 expression, which runs in linear
    time. A moderator's term can't cause catastrophic backtracking.
- **Actions.**
  - `block` refuses the text with 422 `problems/blocked-by-rule`. The
    message names no rule, so the rules can't be probed.
  - `review` saves the text and files a report from the safety filter
    (a fixed system reporter id). It goes to the moderators' normal
    queue, on the comment, the video, or for a direct message the
    sender's account.
  - Deciding a filter report sends no notification.
  - The false-positive rate is the share of the rule's review reports
    from the last 30 days that moderators decided as "no violation".
- **Where screening runs.**
  - Screening runs in the services, before the write: content
    (captions at upload), social (comments) and messages (direct
    messages).
  - They depend on a small `moderation/rules` package that only uses
    the moderation store, so there is no import cycle with the
    moderation service.
  - Each core-api instance caches the enabled rules for 15 seconds, and
    a change made on that instance clears its cache at once.
- **Staff APIs.** Each needs the moderator role and step-up MFA, and every
  change is audited:
  - `/v1/moderation/rules` (GET, POST) and `/v1/moderation/rules/{id}` (PUT);
  - `/v1/moderation/rule-tests` (POST, saves nothing);
  - `/v1/moderation/keyword-lists` (GET, POST) and
    `/v1/moderation/keyword-lists/{id}` (PUT; the audit records the terms
    added and removed);
  - `/v1/moderation/blocked-domains` (GET, cursor-paged and searchable)
    and `/v1/moderation/blocked-domains/{domain}` (PUT, DELETE).
- **Screen.** The admin portal shows Rules & filters with three tabs:
  automated rules (on/off switch, edit, new rule), keyword lists and
  blocked domains. It also has the keyword list preview and Test a rule.

## Consequences

- Moderators can stop known scams and phishing links without waiting for
  reports.
- Covered by:
  - the integration test `TestRulesScreenCommentsCaptionsAndMessages`;
  - unit tests for the term and link matchers;
  - the security matrix;
  - contract tests;
  - admin e2e `rules.spec.ts`, with axe and responsive checks.
- Text that matches a review rule is visible until a moderator acts; it
  is not held back.
- Live chat and profile bios are not screened yet.

## Open questions

- OQ-RF1: Hash matching for CSAM and terrorist content (the design's
  "Hash match (CSAM / TVEC)" tab). This needs access to an industry hash
  list and matching service (such as PhotoDNA, NCMEC or the GIFCT hash
  list), legal agreements and a reporting duty. Which provider, and who
  owns the legal side?
- OQ-RF2: The "Rate limits" tab. Limits are set in the gateway (ADR 0004)
  and changed by deployment today. Should moderators change them at run
  time, and within what bounds?
- OQ-RF3: Should "review" hold text back (invisible to others) until a
  moderator decides, rather than publishing it at once?
- OQ-RF4: Which other surfaces to screen: live chat, profile names and
  bios, hashtags?
- OQ-RF5: Language-aware matching (word boundaries, look-alike characters,
  non-Latin scripts), and whether an ML classifier joins keyword rules.
