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

## Problems

| What you see | What to do |
| --- | --- |
| The file picker will not offer the file | It is not MP4, MOV or WebM: convert it to MP4 |
| "Upload failed" with a reason about size | Trim or compress the video |
| Upload stops partway | Check the connection and upload again; the upload link lasts 15 minutes |
| "Too many requests" | Wait a minute; each user can make 300 requests a minute |
| Signed out unexpectedly | Sign in again |
