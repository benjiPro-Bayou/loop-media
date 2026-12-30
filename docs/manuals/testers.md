# Testing the mobile app (test APK)

Audience: testers. How to install the Android test build of the Loop app,
point it at a Loop server, and sign in with sample data.

## 0. The demo APK (no server needed)

To try the app without any Loop server, install the **demo APK**:
download `loop-demo.apk` from the repository's **demo-apk** pre-release
(Releases page) on the phone and open it. It is named **Loop (demo)**.

The demo answers its own API calls from sample data built into the app
(`frontend/apps/mobile-client/src/lib/demo`): any sign-in button opens it
as `loop.tester`, and the feed, comments, likes, follows, profiles, search,
inbox and messages (people reply after a moment), activity, LIVE rooms with
chat and gifts, coins (700 to start; buying adds coins at once, nothing is
charged), shop and orders, analytics, support, reports and settings all
work. Posting a video from the gallery adds it to your profile and the
feed. Nothing leaves the phone, and everything resets when the app is
closed. Going LIVE shows your camera and pretends to be on air. Build it
locally with `LOOP_DEMO_BUILD=1`, or as a web page with
`EXPO_PUBLIC_DEMO=1 npm run export:web`. The sample clips come from
`scripts/demo-clips.sh`.

## 1. Get the APK

Every pull request and every change on `main` that touches the mobile app
builds one (GitHub Actions, workflow **android**):

1. Open the repository's **Actions** tab, choose **android**, and open the
   latest green run (or press **Run workflow**; you can type the default
   server address there).
2. Under **Artifacts**, download **loop-test-apk**. It holds
   `loop-test-<commit>.apk` and `SHA256SUMS`. Artifacts are kept 30 days.

The test build is named **Loop (test)**, is signed with a development key,
and is allowed to use plain HTTP on the local network. It is for internal
testing only; never publish it.

## 2. Install it

On the Android phone (Android 8 or later): copy the APK over, open it, and
allow "Install unknown apps" for the app you opened it from. Or, with USB
debugging on: `adb install loop-test-<commit>.apk`.

## 3. Point it at a Loop server

The sign-in screen shows **Server: http://localhost:8080** with a **Change** link. Tap
**Change**, type the address, and tap **Save**. Change servers while
signed out.

- **A deployed server** (HTTPS): type its address, for example
  `https://api.loop.example.internal`.
- **The Compose stack on a laptop**, phone connected by USB (or wireless
  debugging): keep `http://localhost:8080` and forward the two ports the
  app uses from the phone to the laptop:

  ```sh
  adb reverse tcp:8080 tcp:8080   # API and sign-in
  adb reverse tcp:9000 tcp:9000   # video uploads (MinIO)
  ```

  The same works on the Android emulator.
- **The Compose stack over Wi-Fi without adb** is not supported yet: the
  stack signs tokens for `localhost` (open question OQ-I2).

## 4. Sample data and sign-in

On the machine running the stack:

```sh
docker compose -f compose.dev.yml up -d --wait
bash infra/compose/seed.sh
docker compose -f compose.dev.yml exec vault-agent cat /secrets/keycloak-init/creator-password
```

Sign in as `creator`, `maya.okafor`, `leo.martins`, `ana.silva` or
`kenji.watanabe`, all with that password. The feed then has 18 sample
videos (some with Amharic and Afaan Oromo captions) with comments, likes
and follows, and each sample creator has about 700 test coins for gifts. Videos play as HLS streams once the media worker has
scanned and transcoded them, which takes a few seconds per video after
seeding.

## 5. What to check

The app has every screen of the Loop app design except Shop, which is out
of the first release. Tap **Log in** on the welcome screen to sign in;
**Use phone or email** opens sign-up.

What works against the server today: sign-in and sign-up (email, through
Keycloak), the feed with video playback, comments, upload and post (each
upload is virus-scanned and transcoded before it is published), your own
videos on **Me**, likes, saves, follows and blocks, profile counts, search,
activity, inbox and direct messages, Go LIVE and watching LIVE, analytics,
reports and **My reports**, account status and appeals, help and support
tickets, and the account and security pages (they open Keycloak's account
console). Sign up from the app is on: it opens Keycloak's registration page.

A message from someone you don't follow goes to **Inbox**, then **Message
requests**, until you tap **Accept** or reply. Search does not show people
you blocked or who blocked you, or their videos.

Coins and gifts: **Settings**, **Coins** shows your balance and coin packs
in birr and US dollars. Buying opens a test checkout page with **Pay
(test)** and **Decline**; no money moves. In someone else's LIVE stream,
tap a gift in the gift bar to send it.

The test APK fills an empty inbox or activity list with the design's
sample content, marked with a **PREVIEW** label; release builds show an
empty state there instead. Recording uses the phone camera with live
filters, beauty, effects and AR masks, and the Edit screen has text,
stickers, voice, captions and trim. Sign up with a phone number (+251):
in the test stack no SMS is sent and the code is always **123456**
(`LOOP_SMS_FAKE_CODE`; it is also printed in the core-api log). Streaming from the phone camera works on Android
and iPhone. To try the newer features:

- **For You and Amharic:** **Settings**, **Language** picks the app
  language (English or አማርኛ) and the video languages For You prefers.
- **Automated moderation:** five different testers reporting one video
  within an hour take it out of view until a moderator decides it; the
  same comment posted four times in ten minutes is refused. The test
  stack has stand-ins for the image classifier and the child-safety hash
  list, with test clips in `infra/compose/testdata/`: upload
  `classifier-hold-test.mp4` (magenta) and it is held for a moderator,
  `classifier-review-test.mp4` (orange) is published and queued for
  review, and `hash-match-test.mp4` opens a safety case and suspends the
  uploader, so use a throwaway account for that one.
- **Comments and gifts:** as one sample creator, comment on another's
  video and like the comment; sign in as that creator, open the comments
  and tap **Send gift** on "Reward your best commenter". Reply, pin, edit
  and delete are under each comment.
- **Passwords:** **Settings**, **Account**, **Change password**. The
  **Forgot password?** email arrives at http://localhost:8025.
- **LIVE battles:** with two testers LIVE, one taps **Start a battle** on
  the on-air screen and picks the other; viewers see both side by side
  and gifts move the score bar.

- Sign in, scroll the feed, open comments, add a comment, post a video.
- Record a clip with **+**, play it back in Edit, and post it.
- Camera looks: in Create tap **Filters**, **Beauty** or **Effects**, pick
  a look and check the camera shows it live (also in Duet and the Go LIVE
  preview). Record, check Edit plays the clip with the look, post it, and
  check the published video in the feed carries the same look. A gallery
  upload can get a look from Post → **Filters & effects**.
- Go LIVE from an Android phone: pick a look (try Mono and Slim face),
  select **Go LIVE**, and watch the stream from a second phone or the web.
  Check viewers see the same look and slimming, the front camera is not
  mirrored for viewers, sound arrives, **Audio** mutes it, **Flip** works
  while LIVE, and leaving the app for a few seconds does not end the
  stream. Note the phone model if the picture is rotated or stretched.
- Face slimming: in **Beauty**, move **Slim face** up with your face in
  view (front and back camera, phone upright and sideways). Check the
  cheeks and jaw narrow smoothly without wobbling, and that the posted
  video shows the same slimming.
- Walk every tab (Home, Discover, Inbox, Me) and the settings pages.
- Small phones (5 inch), large phones and tablets: the app keeps a
  phone-width column centred on tablets. It runs in portrait only.
- Report problems with the time, the screen, and the request ID shown in
  the error, if any.
