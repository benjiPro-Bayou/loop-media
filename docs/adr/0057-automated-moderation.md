# ADR 0057: Automated moderation

- Status: Accepted
- Date: 2026-12-18
- Builds on: ADR 0015 (moderation gate, new-account hold), ADR 0024 (keyword and link rules), ADR 0054 (child-safety hash matching)
- Decision D8 of the implementation plan (release 3), accepted by Sol on 18 Dec 2026

## Context

Moderators so far see user reports, keyword-rule hits, the new-account
hold and hash-list matches. At launch volume (50,000 daily users, D9)
they need the system to catch the obvious cases first and to act fast
when a video is clearly causing harm, in Amharic as well as English.

## Decision

1. **Visual classifier.** The media worker already decodes one frame a
   second for hash matching; up to 12 of those frames, spread over the
   video, go to an on-prem classifier service
   (`LOOP_CLASSIFIER_URL`, Helm `mediaWorker.classifierURL`) with a small
   JSON contract: `{"images": [base64 JPEG]}` in, one `{label: score}`
   per image out. The highest score per label travels with
   `media.transcoded` (`labels`). core-api applies the policy:
   - nudity, sexual, violence or gore at **0.85 or more**: the video is
     held (`in_review`, not published) with the report "Automated hold:
     visual classifier";
   - **0.60 to 0.85**: published, with the report "Automated review:
     visual classifier" in the queue;
   - below: published.
   A moderator clears ("no violation", which publishes a held video) or
   takes action (removes it). If the classifier is down, videos go on
   unscored and the worker logs it: reports and moderators still apply.
2. **Report surges.** When 5 different people (or 3 choosing Minor
   safety, Self-harm or suicide, Violence or dangerous acts, or Nudity or
   sexual content) report one video within an hour, it is taken out of
   view (`video.held`; search drops it) with the report "Automated hold:
   many reports". One person cannot do it alone (one open report per
   reporter and target). Once a moderator clears a surge hold, later
   reports go to the queue without taking the video down again. Audited
   as `video.auto_held` by the system.
3. **Comment spam.** The same comment text more than 3 times in 10
   minutes, or more than 40 comments in 10 minutes, is refused (422) with
   a plain message.
4. **Amharic spelling variants.** Keyword rules fold the Ge'ez homophone
   letters (ሐ and ኀ to ሀ, ሠ to ሰ, ዐ to አ, ፀ to ጸ, with all their vowel
   orders), so a term written one way matches the others. Existing lists
   need no change.

## Consequences

- No new personal data: scores live only on the event and in the report
  text; frames are not stored.
- A held popular video loses its place in feeds until cleared; release
  publishes it again with a new publish time.
- Thresholds are constants in code (`safety.HoldScore`, `ReviewScore`,
  `moderation.SurgeReporters`, `SurgeSevere`); tune from queue outcomes.

## Open questions

- OQ-AM1: which classifier model to run behind the contract (an
  open-weights NSFW and violence image model on CPU is enough at launch
  volume), and its accuracy on Ethiopian content; staging runs without
  one until chosen.
- OQ-AM2: tune thresholds from moderator decisions (share of automated
  holds cleared as "no violation").
- OQ-AM3: Amharic keyword lists (scams, hate speech) written with local
  trust and safety staff.
