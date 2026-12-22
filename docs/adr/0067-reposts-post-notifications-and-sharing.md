# ADR 0067: Reposts, post notifications, sharing to a chat, help center

- Status: Accepted
- Date: 2026-12-22
- Builds on: ADR 0013 (notifications and messages), ADR 0062 (video lists),
  ADR 0015 (media pipeline)

## Context

Several buttons in the apps did nothing: Reposts, Post notifications,
Suggested accounts, Playback speed, Captions, Help center, and Share to
Message, which only opened the inbox. Some settings rows had no feature
behind them.

## Decision

1. **Reposts.** `PUT` and `DELETE /videos/{id}/repost`. Only someone else's
   public video can be reposted. `GET /users/{id}/reposts` lists them,
   latest first, under the same privacy rules as the profile. A repost does
   not go into followers' feeds.
2. **Post notifications.** The bell on the profile of someone you follow.
   Each new video they publish adds a `new_post` notification and a push.
   Friends-only videos tell friends only, and private ones nobody. It ends
   when you stop following.
3. **Suggested accounts.** `GET /users/{id}/suggestions`: up to 20 accounts
   this user's followers also follow. It leaves out blocks, accounts you
   follow, and people who turned off "Suggest your account to others".
4. **Sharing to a chat.** A message can carry a `video_id`. The chat shows a
   card, and each viewer's own access decides whether it opens. The body
   stays required, so older apps still show "Shared a video".
5. **Playback speed** (0.5, 1, 1.5, 2) is kept from video to video until the
   app or page is closed.
6. **Help center.** One set of questions and answers for phone and web
   (`packages/api-client/src/help.ts`), with search. It works offline, and
   on the phone before signing in.
7. **Removed**: the Captions switch (captions are drawn into the video),
   Story, voice message and emoji buttons, and the settings rows Request
   verification, Business account, Switch accounts, Security alerts, Save
   login info and Sync contacts. They come back with their feature.

Two faults found on the way are fixed here:

- **A restored video could not play.** Removing a video deleted its served
  files, so one that won its appeal came back broken. media-worker now
  moves them to `removed/<video id>/` in the media bucket, which the public
  cannot read, and `video.restored` moves them back. The purge deletes both.
- **The web messages page crashed** in Chrome versions where
  `scrollIntoView` returns a promise.

## Consequences

- The media worker's storage policy gains read access to `media/removed/`.
  Run `minio-init` (or `buckets.sh`) again when upgrading.
- Videos removed before this change have no served files to bring back.

## Open questions

None.
