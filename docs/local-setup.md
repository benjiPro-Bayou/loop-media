# Run Loop on your own computer

Audience: anyone who wants the whole of Loop on a Mac or Linux laptop, with
sample data and no outside accounts. Payments, SMS, email, push and the
image classifier are local stand-ins; nothing leaves the computer.

## 1. What you need

- **Docker Desktop**, open and running
  (<https://www.docker.com/products/docker-desktop/>; on Apple silicon pick
  the Apple chip version). Give it at least 4 GB of memory (6 GB if the Mac
  has 16 GB or more): Settings >
  Resources > Memory. 25 GB of free disk is enough.
- **git**, **curl** and **jq**. Recent macOS has all three (git comes with
  `xcode-select --install`); if jq is missing: `brew install jq`.

## 2. Start

```sh
git clone https://github.com/benjiPro-Bayou/loop-media.git
cd loop-media
./loop start
```

The first start downloads and builds everything, which takes 10 to 30
minutes. After that it takes a few minutes at most. At the end it prints the
addresses, the account names and their passwords (`./loop accounts` shows
them again).

| Address | What |
| --- | --- |
| http://localhost:3000 | Web app |
| http://localhost:8081 | Phone app, in the browser |
| http://localhost:3001 | Admin portal (`admin`; `staff` for moderation) |
| http://localhost:3002 | Finance portal (`finance` requests, `finance-approver` approves) |
| http://localhost:3003 | Help desk portal (`staff`) |
| http://localhost:3004 | Business portal (`staff`) |
| http://localhost:8025 | Every email Loop sends |

The portals ask for an authenticator app (Google Authenticator or similar)
the first time each account signs in. Lost it? `./loop reset-otp admin`.

All browser tabs share one sign-in per site. To be two people at once, use
a private window for the second one.

## 3. Every day

| Task | Command |
| --- | --- |
| Start, or update after `git pull` | `./loop start` |
| Stop and keep the data | `./loop stop` |
| See what is running | `./loop status` |
| Read a service's log | `./loop logs core-api` |
| Check that everything works | `./loop check` |
| Delete all local data | `./loop reset` |

## 4. The phone app on an Android phone

1. Install the test app ([testers.md](manuals/testers.md), sections 1 and 2).
2. Turn on USB debugging on the phone and connect it with a cable.
3. Run `./loop phone` (needs adb: `brew install --cask android-platform-tools`).
4. Open **Loop (test)** and sign in. Keep the server at `http://localhost:8080`.

Run `./loop phone` again after unplugging the phone. It also works with the
Android emulator. The "demo" app is different: it has built-in sample data
and never talks to a server.

## 5. Laptop mode and full mode

`./loop start` uses about 2 GB of memory once it runs, much less than the
full development stack:

- The virus scanner knows only the harmless EICAR test file, not real
  viruses. Only upload files you trust.
- There is no log, metric or trace storage, so **Logs** and the incident
  numbers in the admin portal are empty.

`./loop start --full` runs everything (give Docker 10 GB). The choice is
remembered; `./loop start --lite` goes back. Your data stays.

## 6. When something goes wrong

| What you see | What to do |
| --- | --- |
| "ports are used by another program" | Close that program. `lsof -nP -iTCP:3000 -sTCP:LISTEN` shows which one uses port 3000. |
| A service stops by itself, or exit code 137 | Docker ran out of memory. Raise it in Docker Desktop, then `./loop start`. |
| "Too Many Requests" while downloading | Docker Hub limits downloads. Sign in to Docker Desktop (free account) or wait an hour, then `./loop start`. |
| Something does not work after the Mac restarted | `./loop start`. The secret store locks itself on restart and this unlocks it. |
| Nothing helps | `./loop reset`, then `./loop start`. This deletes the local data. |
