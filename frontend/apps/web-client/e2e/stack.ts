import { execFileSync } from "node:child_process";
import { createHmac } from "node:crypto";
import { readFileSync } from "node:fs";
import path from "node:path";

const root = path.resolve(__dirname, "../../../..");
const compose = ["compose", "-f", path.join(root, "compose.dev.yml")];

/** A development user's password, read from the Vault agent's files. */
export function devPassword(user: "creator" | "staff" | "finance" | "finance-approver" | "admin"): string {
  const file = user === "admin" ? "admin-user-password" : `${user}-password`;
  return execFileSync("docker", [...compose, "exec", "-T", "vault-agent", "cat", `/secrets/keycloak-init/${file}`], { encoding: "utf8" }).trim();
}

/** Waits until media-worker has scanned and transcoded the video and core-api has published it. */
export function publish(videoId: string, timeoutMs = 180_000): void {
  if (!/^[0-9a-f-]{36}$/.test(videoId)) throw new Error(`not a video id: ${videoId}`);
  const deadline = Date.now() + timeoutMs;
  let state = "";
  while (Date.now() < deadline) {
    state = execFileSync("docker", [...compose, "exec", "-T", "postgres", "psql", "-U", "postgres", "-d", "loop", "-qtA",
      "-c", `SELECT state FROM content.videos WHERE id = '${videoId}'`], { encoding: "utf8" }).trim();
    if (state === "published") return;
    if (state === "rejected") throw new Error(`video ${videoId} was rejected by the media pipeline`);
    execFileSync("sleep", ["2"]);
  }
  throw new Error(`video ${videoId} not published in ${timeoutMs / 1000}s (state: ${state})`);
}

/** A real 2-second H.264/AAC clip: the media pipeline rejects anything that is not a video. */
export function fakeVideo(name = "loop-e2e.mp4") {
  return { name, mimeType: "video/mp4", buffer: readFileSync(path.join(root, "backend/internal/media/testdata/clip.mp4")) };
}

/** Dev only: a test LIVE encoder publishing to OvenMediaEngine with a stream key (infra/compose/dev-encoder.sh). */
export function startEncoder(streamKey: string, name = "loop-e2e-encoder"): void {
  execFileSync("bash", [path.join(root, "infra/compose/dev-encoder.sh"), "start", streamKey, name], { cwd: root, stdio: "ignore" });
}

export function stopEncoder(name = "loop-e2e-encoder"): void {
  execFileSync("bash", [path.join(root, "infra/compose/dev-encoder.sh"), "stop", name], { cwd: root, stdio: "ignore" });
}

/** Dev only: clears a user's OTP device so a test can enrol a known one. */
export function resetOtp(user: string): void {
  execFileSync("bash", [path.join(root, "infra/compose/dev-reset-otp.sh"), user], { cwd: root, stdio: "ignore" });
}

/** Dev only: records money owed to a payee (stand-in for gift earnings). */
export function credit(payee: string, currency: string, minor: number): void {
  execFileSync("bash", [path.join(root, "infra/compose/dev-credit.sh"), payee, currency, String(minor)], { cwd: root, stdio: "ignore" });
}

/** RFC 6238 TOTP (SHA-1, 6 digits, 30 s), as an authenticator app computes it. */
export function totp(base32: string, at = Date.now()): string {
  const alpha = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";
  let bits = "";
  for (const c of base32.replace(/[\s=]/g, "").toUpperCase()) bits += alpha.indexOf(c).toString(2).padStart(5, "0");
  const key = Buffer.from((bits.match(/.{8}/g) ?? []).map((b) => parseInt(b, 2)));
  const ctr = Buffer.alloc(8);
  ctr.writeBigUInt64BE(BigInt(Math.floor(at / 30_000)));
  const h = createHmac("sha1", key).update(ctr).digest();
  const o = h[h.length - 1]! & 15;
  return String((h.readUInt32BE(o) & 0x7fffffff) % 1_000_000).padStart(6, "0");
}

/**
 * Signs a staff user in through Keycloak on the current page, enrolling a
 * fresh OTP device (call resetOtp first). Returns the OTP secret.
 */
export async function staffSignIn(page: import("@playwright/test").Page, user: Parameters<typeof devPassword>[0]): Promise<string> {
  await page.locator("#username").fill(user);
  await page.locator("#password").fill(devPassword(user));
  await page.locator("#kc-login").click();
  const manual = page.locator("#mode-manual");
  await manual.click();
  const secret = (await page.locator("#kc-totp-secret-key").innerText()).trim();
  // Keycloak rejects a code whose 30-second window has passed by the time
  // it checks it. Submit, wait until the browser has left Keycloak, and if
  // the form is still there, try once more with the next window's code.
  for (let attempt = 0; attempt < 2; attempt++) {
    await page.locator("#totp").fill(totp(secret));
    await page.locator("#saveTOTPBtn").click();
    const left = await page
      .waitForURL((u) => !u.pathname.startsWith("/auth/"), { timeout: 15_000 })
      .then(() => true, () => false);
    if (left) return secret;
    const wait = 30_000 - (Date.now() % 30_000) + 500;
    await page.waitForTimeout(wait);
  }
  throw new Error(`OTP enrolment for ${user} did not complete: still on ${page.url()}`);
}

/**
 * Dev only: counts one view of the creator's newest published video by a
 * made-up viewer (own views are never counted), so analytics has data.
 * Returns the video id, or null when the creator has no published video.
 */
export function seedView(creatorId: string): string | null {
  if (!/^[0-9a-f-]{36}$/.test(creatorId)) throw new Error(`not a user id: ${creatorId}`);
  return (
    psql(`WITH v AS (SELECT id FROM content.videos WHERE creator_id = '${creatorId}' AND state = 'published' ORDER BY published_at DESC LIMIT 1)
     INSERT INTO analytics.video_views (video_id, creator_id, viewer_id, window_at, source, watched_ms)
     SELECT id, '${creatorId}', gen_random_uuid(), date_trunc('hour', now()), 'feed', 4200 FROM v RETURNING video_id`) || null
  );
}

function psql(sql: string): string {
  return execFileSync("docker", [...compose, "exec", "-T", "postgres", "psql", "-U", "postgres", "-d", "loop", "-qtA", "-c", sql], { encoding: "utf8" }).trim();
}

/** Dev only: lifts any moderator restriction on a user (test clean-up). */
export function clearStanding(userId: string): void {
  if (!/^[0-9a-f-]{36}$/.test(userId)) throw new Error(`not a user id: ${userId}`);
  psql(`DELETE FROM moderation.account_standing WHERE user_id = '${userId}'`);
}

/** Dev only: the creator's newest published video that finished processing, or null. */
export function newestPublished(creatorId: string): string | null {
  if (!/^[0-9a-f-]{36}$/.test(creatorId)) throw new Error(`not a user id: ${creatorId}`);
  return psql(`SELECT id FROM content.videos WHERE creator_id = '${creatorId}' AND state = 'published' AND media_prefix IS NOT NULL ORDER BY published_at DESC LIMIT 1`) || null;
}

/** Dev only: puts a video back to published (test clean-up after a take-down). */
export function republish(videoId: string): void {
  if (!/^[0-9a-f-]{36}$/.test(videoId)) throw new Error(`not a video id: ${videoId}`);
  psql(`UPDATE content.videos SET state = 'published' WHERE id = '${videoId}' AND state = 'removed' AND media_prefix IS NOT NULL`);
}

/**
 * Dev only: removes a video as if another moderator had taken it down, so
 * the dev staff user (the only moderator) can review the appeal (ADR 0023).
 */
export function seedRemoval(videoId: string, creatorId: string, reason = "Spam or scams"): void {
  if (!/^[0-9a-f-]{36}$/.test(videoId) || !/^[0-9a-f-]{36}$/.test(creatorId)) throw new Error("not an id");
  if (!/^[A-Za-z ]+$/.test(reason)) throw new Error(`unexpected reason: ${reason}`);
  psql(`UPDATE content.videos SET state = 'removed' WHERE id = '${videoId}' AND state = 'published';
        INSERT INTO moderation.video_removals (video_id, creator_id, reason, actor_id) VALUES ('${videoId}', '${creatorId}', '${reason}', gen_random_uuid())
        ON CONFLICT (video_id) DO UPDATE SET reason = EXCLUDED.reason, actor_id = EXCLUDED.actor_id, removed_at = now();
        DELETE FROM moderation.appeals WHERE target_id = '${videoId}'`);
}

/**
 * Dev only: stores an open dead letter for the notifications consumer
 * with a subject no consumer acts on, so replaying it is harmless. Returns
 * the subject, which is unique per call.
 */
export function seedDeadLetter(): string {
  const subject = `e2e.deadletter_${Date.now()}`;
  psql(`INSERT INTO platform.dead_letters (id, consumer, subject, event_id, payload, error, deliveries, first_failed_at, last_failed_at)
    VALUES (gen_random_uuid(), 'notifications', '${subject}', gen_random_uuid(), '{"e2e": true}', 'e2e: simulated outage', 20, now(), now())`);
  return subject;
}

/** Dev only: a user's id by handle, or null. */
export function userIdByHandle(handle: string): string | null {
  if (!/^[a-z0-9_.-]{1,40}$/.test(handle)) throw new Error(`not a handle: ${handle}`);
  return psql(`SELECT id FROM users.users WHERE handle = '${handle}'`) || null;
}

/**
 * Dev only: writes a user.followed event from a made-up follower to the
 * outbox, as social would, so the followee gets a follow notification.
 * Returns the event id, which is also the notification's id.
 */
export function seedFollow(followeeId: string): string {
  if (!/^[0-9a-f-]{36}$/.test(followeeId)) throw new Error(`not a user id: ${followeeId}`);
  return psql(`INSERT INTO platform.outbox (id, subject, payload, created_at)
    VALUES (gen_random_uuid(), 'user.followed', jsonb_build_object('follower_id', gen_random_uuid(), 'followee_id', '${followeeId}'::uuid), now()) RETURNING id`);
}

/**
 * Dev only: records a bank transfer for the advertiser registered for
 * this account, as finance would (top-up row plus a balanced ledger
 * entry: debit bank_clearing, credit advertiser_balance), so ads ops can
 * approve campaigns without signing in to the finance portal.
 */
export function seedTopUp(accountId: string, currency: string, minor: number): void {
  if (!/^[0-9a-f-]{36}$/.test(accountId)) throw new Error(`not a user id: ${accountId}`);
  if (!/^[A-Z]{3}$/.test(currency) || !Number.isSafeInteger(minor) || minor < 1) throw new Error("bad amount");
  psql(`BEGIN;
    INSERT INTO payments.accounts (id, code, owner_id, currency)
    SELECT gen_random_uuid(), 'bank_clearing', NULL, '${currency}'
    WHERE NOT EXISTS (SELECT 1 FROM payments.accounts WHERE code = 'bank_clearing' AND owner_id IS NULL AND currency = '${currency}');
    WITH adv AS (SELECT id FROM ads.advertisers WHERE account_id = '${accountId}'),
    t AS (
      INSERT INTO ads.top_ups (id, advertiser_id, currency, amount_minor, bank_reference, recorded_by)
      SELECT gen_random_uuid(), id, '${currency}', ${minor}, 'e2e transfer', gen_random_uuid() FROM adv RETURNING id, advertiser_id, recorded_by
    ), bal AS (
      INSERT INTO payments.accounts (id, code, owner_id, currency)
      SELECT gen_random_uuid(), 'advertiser_balance', advertiser_id, '${currency}' FROM t
      ON CONFLICT (code, owner_id, currency) DO UPDATE SET code = EXCLUDED.code RETURNING id
    ), bank AS (
      SELECT id FROM payments.accounts WHERE code = 'bank_clearing' AND owner_id IS NULL AND currency = '${currency}' LIMIT 1
    ), je AS (
      INSERT INTO payments.journal_entries (id, kind, reference, created_by) SELECT gen_random_uuid(), 'ad_top_up', t.id, t.recorded_by FROM t RETURNING id
    )
    INSERT INTO payments.postings (id, journal_entry_id, account_id, amount_minor, currency)
    SELECT gen_random_uuid(), je.id, bank.id, ${minor}, '${currency}' FROM je, bank
    UNION ALL
    SELECT gen_random_uuid(), je.id, bal.id, -${minor}, '${currency}' FROM je, bal;
    COMMIT;`);
}

/** Dev only: a verified advertiser with a made-up account, by name. Returns its id. */
export function seedAdvertiser(name: string): string {
  if (!/^[A-Za-z0-9 ]{1,60}$/.test(name)) throw new Error(`unexpected name: ${name}`);
  return psql(`INSERT INTO ads.advertisers (id, name, category, country, account_id, kyb_status, kyb_decided_at, created_by)
    VALUES (gen_random_uuid(), '${name}', 'retail', 'US', gen_random_uuid(), 'verified', now(), gen_random_uuid()) RETURNING id`);
}
