import { randomUUID } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";
import { expectAccessible } from "./a11y";
import { devPassword, fakeVideo, publish } from "./stack";

// Reposts, post notifications, suggested accounts, sending a video to a
// chat, playback speed and the help center (ADR 0067), as the sample
// creators maya.okafor and leo.martins, who follow each other (seed.sh).
const API = process.env.LOOP_API_URL ?? "http://localhost:8080";
type User = "maya.okafor" | "leo.martins";

async function api<T>(user: User, method: string, path: string, body?: unknown): Promise<T> {
  const t = await fetch(`${API}/auth/realms/loop/protocol/openid-connect/token`, {
    method: "POST",
    body: new URLSearchParams({ grant_type: "password", client_id: "loop-dev-cli", username: user, password: devPassword("creator") }),
  });
  const { access_token } = (await t.json()) as { access_token: string };
  const r = await fetch(`${API}/v1${path}`, {
    method,
    headers: { Authorization: `Bearer ${access_token}`, "Content-Type": "application/json", "Idempotency-Key": randomUUID() },
    ...(body ? { body: JSON.stringify(body) } : {}),
  });
  if (!r.ok) throw new Error(`${method} ${path}: ${r.status} ${await r.text()}`);
  return (r.status === 202 || r.status === 204 ? undefined : await r.json()) as T;
}

/** Uploads a clip as the user and waits until it is published. */
async function upload(user: User, caption: string): Promise<string> {
  const file = fakeVideo();
  const t = await api<{ video_id: string; upload_url: string; required_headers: Record<string, string> }>(user, "POST", "/videos/uploads", {
    content_type: file.mimeType,
    size_bytes: file.buffer.length,
    caption,
  });
  const put = await fetch(t.upload_url, { method: "PUT", headers: t.required_headers, body: new Uint8Array(file.buffer) });
  if (!put.ok) throw new Error(`upload: ${put.status}`);
  await api(user, "POST", `/videos/${t.video_id}/complete`);
  publish(t.video_id);
  return t.video_id;
}

async function signIn(page: Page, path: string) {
  await page.goto(path);
  await page.locator("#username").fill("maya.okafor");
  await page.locator("#password").fill(devPassword("creator"));
  await page.locator("#kc-login").click();
}

test("the bell tells a follower about a new video, which they repost and send on", async ({ page }) => {
  test.setTimeout(150_000);
  const mayaId = (await api<{ id: string }>("maya.okafor", "GET", "/users/me")).id;
  const leoId = (await api<{ id: string }>("leo.martins", "GET", "/users/me")).id;
  await api("maya.okafor", "PUT", `/users/${leoId}/follow`);
  await api("maya.okafor", "DELETE", `/users/${leoId}/post-notifications`);

  await signIn(page, `/u/${leoId}`);
  const bell = page.getByRole("button", { name: "Post notifications" });
  await expect(bell).toHaveAttribute("aria-pressed", "false");
  await bell.click();
  await expect(bell).toHaveAttribute("aria-pressed", "true");
  await page.getByRole("button", { name: "Suggested accounts" }).click();
  await expect(page.getByRole("region", { name: "Suggested accounts" }).getByText("Loading…")).toHaveCount(0);
  await expectAccessible(page, "web-profile-bell");

  const caption = `repost me ${Date.now()}`;
  const id = await upload("leo.martins", caption);
  try {
    await page.goto("/inbox");
    const news = page.locator(`a[href="/v/${id}"]`, { hasText: "posted a new video." });
    await expect(async () => {
      await page.reload();
      await expect(news).toBeVisible({ timeout: 4_000 });
    }).toPass({ timeout: 45_000 });
    await news.click();

    const repost = page.getByRole("button", { name: /^Repost/ });
    await repost.click();
    await expect(repost).toHaveAttribute("aria-pressed", "true");
    await page.getByRole("button", { name: "Send", exact: true }).click();
    const sheet = page.getByRole("region", { name: "Send to" });
    await sheet.getByRole("textbox", { name: "Add a message" }).fill("look at this");
    await sheet.getByRole("button", { name: "Send to @leo.martins" }).click();
    await expect(sheet.getByText("Sent")).toBeVisible();
    await expectAccessible(page, "web-send-video");

    const { id: chat } = await api<{ id: string }>("maya.okafor", "POST", "/conversations", { user_id: leoId });
    await page.goto(`/messages/${chat}`);
    const card = page.getByRole("list", { name: "Messages" }).locator(`a[href="/v/${id}"]`);
    await expect(card).toContainText("@leo.martins");
    await expect(page.getByText("look at this").last()).toBeVisible();
    await expectAccessible(page, "web-shared-video");

    await page.goto(`/u/${mayaId}`);
    await page.getByRole("tab", { name: "Reposts" }).click();
    await expect(page.locator(`a[href="/v/${id}"]`)).toBeVisible();
  } finally {
    await api("leo.martins", "DELETE", `/videos/${id}`);
    await api("maya.okafor", "DELETE", `/users/${leoId}/post-notifications`);
  }
});

test("playback speed stays from one video to the next", async ({ page }) => {
  await signIn(page, "/");
  const speed = page.getByRole("button", { name: /^Playback speed/ });
  await speed.click();
  await expect(speed).toHaveText("1.5×");
  await expect.poll(() => page.locator("video.player").evaluate((v: HTMLVideoElement) => v.playbackRate)).toBe(1.5);
  await page.getByRole("button", { name: "Next video" }).click();
  await expect(speed).toHaveText("1.5×");
  await expect.poll(() => page.locator("video.player").evaluate((v: HTMLVideoElement) => v.playbackRate)).toBe(1.5);
});

test("the help center answers a search", async ({ page }) => {
  await signIn(page, "/help");
  await page.getByRole("searchbox", { name: "Search for help" }).fill("change password");
  await page.getByText("How do I change my password?").click();
  await expect(page.getByText("Forgot password?")).toBeVisible();
  await expect(page.getByText("What is a repost?")).toHaveCount(0);
  await expectAccessible(page, "web-help");
});
