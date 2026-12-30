import { randomUUID } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";
import { devPassword, fakeVideo, publish } from "../../web-client/e2e/stack";

// Reposts, post notifications, sending a video to a chat, playback speed
// and the help center on the phone app (ADR 0067), as the sample creators
// maya.okafor and leo.martins, who follow each other (seed.sh).
test.use({ actionTimeout: 15_000 });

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

async function signIn(page: Page) {
  await page.goto("/");
  const [popup] = await Promise.all([page.waitForEvent("popup"), page.getByRole("button", { name: "Log in" }).click()]);
  await popup.locator("#username").fill("maya.okafor");
  await popup.locator("#password").fill(devPassword("creator"));
  await popup.locator("#kc-login").click();
  await expect(page.getByRole("tab", { name: "For You" })).toBeVisible();
}

/** Opens a screen without a reload: the web build keeps the session in memory. */
async function go(page: Page, path: string) {
  await page.evaluate((p) => {
    window.history.pushState({}, "", p);
    window.dispatchEvent(new PopStateEvent("popstate"));
  }, path);
}

test("the bell, a repost and sending a video to a chat", async ({ page }) => {
  test.setTimeout(150_000);
  const leoId = (await api<{ id: string }>("leo.martins", "GET", "/users/me")).id;
  await api("maya.okafor", "PUT", `/users/${leoId}/follow`);
  await api("maya.okafor", "DELETE", `/users/${leoId}/post-notifications`);
  await signIn(page);
  await go(page, `/u/${leoId}`);
  await page.getByRole("button", { name: "Turn on post notifications" }).click();
  await expect(page.getByRole("button", { name: "Turn off post notifications" })).toBeVisible();
  await expect.poll(async () => (await api<{ viewer_notified: boolean }>("maya.okafor", "GET", `/users/${leoId}`)).viewer_notified).toBe(true);
  await page.getByRole("button", { name: "Suggested accounts" }).click();
  await expect(page.getByRole("button", { name: "Hide suggested accounts" })).toBeVisible();

  const caption = `phone repost ${Date.now()}`;
  const id = await upload("leo.martins", caption);
  try {
    await expect
      .poll(async () => (await api<{ items: { kind: string; video_id?: string }[] }>("maya.okafor", "GET", "/notifications")).items.some((n) => n.kind === "new_post" && n.video_id === id), { timeout: 45_000 })
      .toBe(true);
    await go(page, "/activity");
    await page.getByRole("button", { name: /posted a new video\./ }).first().click();
    await expect(page.getByText(caption).filter({ visible: true })).toBeVisible();

    await page.getByRole("button", { name: "Share", exact: true }).filter({ visible: true }).click();
    await page.getByRole("button", { name: "Repost", exact: true }).click();
    await expect.poll(async () => (await api<{ reposted: boolean }>("maya.okafor", "GET", `/videos/${id}/stats`)).reposted).toBe(true);
    await page.getByRole("button", { name: "Share", exact: true }).filter({ visible: true }).click();
    await expect(page.getByRole("button", { name: "Undo repost" })).toBeVisible();
    await page.getByRole("button", { name: "Message", exact: true }).filter({ visible: true }).click();
    await page.getByRole("button", { name: "Send to @leo.martins" }).click();
    await expect(page.getByRole("button", { name: "Sent to @leo.martins" })).toBeVisible();

    const { id: chat } = await api<{ id: string }>("maya.okafor", "POST", "/conversations", { user_id: leoId });
    await go(page, `/dm/${chat}`);
    await expect(page.getByRole("button", { name: "Shared video by @leo.martins" }).last()).toBeVisible();

    await go(page, "/me");
    await page.getByRole("tab", { name: "Reposts" }).filter({ visible: true }).click();
    await expect(page.getByRole("button", { name: caption }).filter({ visible: true })).toBeVisible();
  } finally {
    await api("leo.martins", "DELETE", `/videos/${id}`);
    await api("maya.okafor", "DELETE", `/users/${leoId}/post-notifications`);
  }
});

test("the playback speed applies to the video", async ({ page }) => {
  await signIn(page);
  await page.getByLabel(/^Video by/).first().click({ delay: 700, position: { x: 80, y: 200 } });
  await page.getByRole("button", { name: /^Playback speed/ }).click();
  await expect(page.getByRole("button", { name: /^Playback speed/ })).toContainText("1.5×");
  await expect.poll(() => page.locator("video").first().evaluate((v: HTMLVideoElement) => v.playbackRate)).toBe(1.5);
});

test("the help center answers a search", async ({ page }) => {
  await signIn(page);
  await go(page, "/settings");
  await page.getByRole("button", { name: /Help center/ }).click();
  await page.getByRole("textbox", { name: "Search for help" }).fill("change password");
  await page.getByRole("button", { name: "How do I change my password?" }).click();
  await expect(page.getByText(/Forgot password\?/)).toBeVisible();
  await expect(page.getByText("What is a repost?")).toHaveCount(0);
});
