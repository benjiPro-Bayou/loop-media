# Creators and viewers

Web: http://localhost:3000 on the development stack. Mobile: the Loop app
(Expo). Both use the same account.

## Sign in

When you open a page that needs an account, you go to the Loop sign-in page. Enter your username
and password, and you return to Loop signed in. Your session renews itself while you
use the app; after a long time away you sign in again.

## Watch the feed

The home page shows published videos one at a time. Use **Next video** and
**Previous video** (or the arrow keys on the web); more videos load as you
reach the end. Select **Comments** on a video to open its page.

## Comment

On a video's page, type in **Add comment** and send. Comments up to 2,000
characters. You can comment only on published videos. **Load more** shows
older comments.

## Upload a video

Web: select **Upload a video**, then **Select file**. Mobile: **Post**, then
**Select a video**.

- Accepted types: MP4, QuickTime (.mov) and WebM. Largest file: 2 GB on the
  development stack (set by the operator).
- Add a **Description** (caption), then upload. A progress bar shows the
  upload; the file goes straight to Loop's storage.
- When it finishes, the video is **uploaded** but not yet public. Today an
  operator publishes it (the review and processing step is not built yet).
  Once published it appears in the feed.

## Go LIVE

Phone: **Create**, then **LIVE**. Add a title (and a topic if you like) and
select **Go LIVE**. Loop shows a **Server** address and a **Stream key**.
Enter both in OBS (Settings, Stream, Service: Custom) or any RTMP encoder
and start streaming; within a few seconds the screen shows **LIVE**, your
time on air and how many people are watching. Select **End LIVE** to stop.

- The key works for this one stream. Keep it private: anyone with it can
  stream as you until the stream ends.
- Streaming straight from the phone camera, gifts and followers-only
  streams are not available yet.

## Watch LIVE

Phone: **LIVE** at the top of the feed opens the stream with the most
viewers. Web: **LIVE** in the menu lists everyone LIVE now. In a stream you
can follow the host, chat (up to 200 characters, 5 messages per 10 seconds)
and share the link. Video runs a few seconds behind the encoder.

## Analytics

Phone: **Profile**, then **Analytics**. Web: **Analytics** in the menu.
Pick the last 7, 28 or 60 days to see your video views, profile views,
likes, comments and new followers. Each one is compared with the period
just before. You also see daily views, where your views came from, and
your most viewed videos with their average watch time. The **LIVE** tab
lists your streams with their peak viewers.

- A view counts once per person per video every 30 minutes. Your own views,
  likes and comments are not counted. Days are in UTC.
- Audience age, locations and earnings are not available yet.

## Problems

| What you see | What to do |
| --- | --- |
| The file picker will not offer the file | It is not MP4, MOV or WebM: convert it to MP4 |
| "Upload failed" with a reason about size | Trim or compress the video |
| Upload stops partway | Check the connection and upload again; the upload link lasts 15 minutes |
| "Too many requests" | Wait a minute; each user can make 300 requests a minute |
| Signed out unexpectedly | Sign in again |
| "Account restricted", "Account suspended" or "Account banned" | A moderator acted on your account for breaking the Community Guidelines; the message gives the reason and the end date, if any. You can still contact support from **Settings**, **Contact support** |
