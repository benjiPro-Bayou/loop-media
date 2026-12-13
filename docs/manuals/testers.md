# Testing the mobile app (test APK)

Audience: testers. How to install the Android test build of the Loop app,
point it at a Loop server, and sign in with sample data.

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
`kenji.watanabe`, all with that password. The feed then has 12 sample
videos with comments. Videos play as HLS streams once the media worker has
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

Parts with no server API yet (trends on Discover, sounds,
screen time and family pairing) show the design's sample content in the
test APK, marked with a **PREVIEW** label; the test APK also fills an empty
inbox or activity list with sample content. Release builds show an empty
state there instead. "Not interested" and settings are kept on the phone
until their APIs exist. Recording uses the phone camera with live
filters, beauty and effects; other editing tools (text, stickers, voice,
captions, trim) and phone sign-up say they are not available yet.
Streaming from the phone camera works on Android; iPhone shows the OBS
server and key.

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
