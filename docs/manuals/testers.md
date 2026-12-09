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

### Offline demo APK (no server)

The same run also produces **loop-demo-apk** (`loop-demo-<commit>.apk`). It
installs as **Loop (demo)**, next to the test build, and needs no Loop
server, no Keycloak and no network: every API call is answered from sample
data bundled in the app (`src/lib/mock.ts`), and any sign-in button signs
you in as `@loop.tester`. Likes, follows, comments, messages, reports and
uploads work but stay in memory until the app is closed. CI opens it on an
Android 14 emulator on every change (the loop-demo-smoke artifact has a
screenshot). Use it to review the UI; use the test build for anything that
must reach a real server.

## 2. Install it

On the Android phone (Android 7.0 or later, 32-bit or 64-bit ARM): copy the APK over, open it, and
allow "Install unknown apps" for the app you opened it from. Or, with USB
debugging on: `adb install loop-test-<commit>.apk`. If Play Protect says
"App blocked to protect your device", tap **More details**, then **Install
anyway**: both APKs are signed with a development key it does not know.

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
videos with comments. Video playback is not built yet (media pipeline), so
each video shows a placeholder.

## 5. What to check

The app has every screen of the Loop app design except Shop, which is out
of the first release. Tap **Log in** on the welcome screen to sign in;
**Use phone or email** opens sign-up.

What works against the server today: sign-in and sign-up (email, through
Keycloak), the feed, comments, upload and post, your own videos on **Me**,
likes, saves, follows and blocks, profile counts, reports and **My
reports**, and the account and security pages (they open Keycloak's
account console). Sign up from the app is on: it opens Keycloak's
registration page.

Screens whose server part is not built yet (search and trends, inbox and
messages, activity, analytics, LIVE, sounds, family pairing) show
the design's sample content in the test APK, marked with a **PREVIEW**
label. Release builds show an empty state there instead. "Not interested"
and settings are kept on the phone until their APIs exist.
Recording uses the phone camera; editing tools, Go LIVE and phone sign-up
say they are not available yet.

- Sign in, scroll the feed, open comments, add a comment, post a video.
- Record a clip with **+**, play it back in Edit, and post it.
- Walk every tab (Home, Discover, Inbox, Me) and the settings pages.
- Small phones (5 inch), large phones and tablets: the app keeps a
  phone-width column centred on tablets. It runs in portrait only.
- Report problems with the time, the screen, and the request ID shown in
  the error, if any.
