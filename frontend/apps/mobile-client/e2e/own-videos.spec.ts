import { randomUUID } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";
import { devPassword, fakeVideo, publish } from "../../web-client/e2e/stack";

// Editing and deleting your own video on the phone app, the liked and
// saved lists, followers, and blocking (ADR 0062), as the sample creators
// maya.okafor and leo.martins (infra/compose/seed.sh).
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
  return (r.status === 204 ? undefined : await r.json()) as T;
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

async function signIn(page: Page, user: string) {
  await page.goto("/");
  const [popup] = await Promise.all([page.waitForEvent("popup"), page.getByRole("button", { name: "Log in" }).click()]);
  await popup.locator("#username").fill(user);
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

test("the creator edits and deletes a video; a viewer finds it under Liked and Saved", async ({ page }) => {
  test.setTimeout(150_000);
  const stamp = Date.now();
  const id = await upload("maya.okafor", `before ${stamp}`);
  await api("maya.okafor", "PUT", `/videos/${id}/like`);
  await api("maya.okafor", "PUT", `/videos/${id}/save`);

  await signIn(page, "maya.okafor");
  await go(page, "/me");
  await page.getByRole("tab", { name: "Liked" }).click();
  await expect(page.getByRole("button", { name: `before ${stamp}` })).toBeVisible();
  await page.getByRole("button", { name: "Saved", exact: true }).click();
  // The profile's tile goes away with its screen; then the one left is Saved's.
  await expect(page.getByRole("heading", { name: "Saved" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Edit profile" })).toBeHidden();
  await page.getByRole("button", { name: `before ${stamp}` }).filter({ visible: true }).click();

  // Share holds Edit and Delete for your own videos. The list opened at
  // this one, so its slide comes first.
  const slide = page.getByLabel("Video by maya.okafor").filter({ visible: true }).first();
  await expect(slide).toContainText(`before ${stamp}`);
  await slide.getByRole("button", { name: "Share", exact: true }).click();
  await page.getByRole("button", { name: "Edit", exact: true }).click();
  await page.getByLabel("Caption").fill(`after ${stamp}`);
  await page.getByRole("button", { name: "Save", exact: true }).last().click();
  await expect(page.getByLabel("Caption")).toHaveCount(0);
  await expect(slide).toContainText(`after ${stamp}`);
  expect((await api<{ caption: string }>("leo.martins", "GET", `/videos/${id}`)).caption).toBe(`after ${stamp}`);

  await slide.getByRole("button", { name: "Share", exact: true }).click();
  await page.getByRole("button", { name: "Delete", exact: true }).click();
  await expect(page.getByText("You can’t undo this.")).toBeVisible();
  await page.getByRole("button", { name: "Delete video" }).click();
  await expect(page.getByText(`after ${stamp}`)).toHaveCount(0);
  await expect(api("maya.okafor", "GET", `/videos/${id}`)).rejects.toThrow("404");
});

test("Following shows the newest video of an account you follow", async ({ page }) => {
  test.setTimeout(90_000);
  const stamp = Date.now();
  const id = await upload("maya.okafor", `followed ${stamp}`);
  const { creator_id } = await api<{ creator_id: string }>("maya.okafor", "GET", `/videos/${id}`);
  await api("leo.martins", "PUT", `/users/${creator_id}/follow`);
  await signIn(page, "leo.martins");
  await page.getByRole("tab", { name: "Following" }).click();
  await expect(page.getByLabel("Video by maya.okafor").first()).toContainText(`followed ${stamp}`);
  await api("maya.okafor", "DELETE", `/videos/${id}`);
});

test("followers open from a profile, and an account can be blocked and unblocked", async ({ page }) => {
  const mayaId = (await api<{ id: string }>("maya.okafor", "GET", "/users/me")).id;
  const leoId = (await api<{ id: string }>("leo.martins", "GET", "/users/me")).id;
  await api("leo.martins", "PUT", `/users/${mayaId}/follow`);
  try {
    await signIn(page, "leo.martins");
    await go(page, `/u/${mayaId}`);
    await page.getByRole("button", { name: /Followers$/ }).click();
    await expect(page.getByText("@leo.martins")).toBeVisible();
    await go(page, `/u/${mayaId}`);
    await page.getByRole("button", { name: "More", exact: true }).last().click();
    await page.getByRole("button", { name: "Block", exact: true }).click();
    await page.getByRole("button", { name: "Block", exact: true }).last().click();
    await expect(page.getByText("You blocked this account.")).toBeVisible();

    await go(page, "/settings/privacy");
    await page.getByRole("button", { name: /^Blocked accounts/ }).click();
    await page.getByRole("button", { name: "Unblock @maya.okafor" }).click();
    await expect(page.getByRole("button", { name: "Block @maya.okafor" })).toBeVisible();
  } finally {
    // Blocking ended the follows; put the sample data back.
    await api("leo.martins", "DELETE", `/users/${mayaId}/block`);
    await api("leo.martins", "PUT", `/users/${mayaId}/follow`);
    await api("maya.okafor", "PUT", `/users/${leoId}/follow`);
  }
});
