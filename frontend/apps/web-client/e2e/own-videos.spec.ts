import { randomUUID } from "node:crypto";
import { expect, test, type Browser, type Page } from "@playwright/test";
import { expectAccessible } from "./a11y";
import { devPassword, fakeVideo, publish } from "./stack";

// Editing and deleting your own video, liking, saving, reporting and
// blocking on the web, and the lists they fill (ADR 0062). leo.martins
// watches a new video by maya.okafor, two sample creators (seed.sh).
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

async function openAs(browser: Browser, user: User, path: string): Promise<Page> {
  const page = await (await browser.newContext()).newPage();
  await page.goto(path);
  await page.locator("#username").fill(user);
  await page.locator("#password").fill(devPassword("creator"));
  await page.locator("#kc-login").click();
  return page;
}

test("like, save, edit and delete a video", async ({ browser }) => {
  test.setTimeout(150_000);
  const stamp = Date.now();
  const id = await upload("maya.okafor", `before ${stamp}`);
  const leoId = (await api<{ id: string }>("leo.martins", "GET", "/users/me")).id;

  // A viewer likes, saves and reports it; it joins their lists.
  const leo = await openAs(browser, "leo.martins", `/v/${id}`);
  await leo.getByRole("button", { name: /^Like/ }).click();
  await leo.getByRole("button", { name: /^Save/ }).click();
  await expect(leo.getByRole("button", { name: "Like 1" })).toHaveAttribute("aria-pressed", "true");
  await expect(leo.getByRole("button", { name: "Save 1" })).toHaveAttribute("aria-pressed", "true");
  await leo.getByRole("button", { name: "Report", exact: true }).click();
  await leo.getByLabel("Why are you reporting it?").selectOption("Spam or scams");
  await expectAccessible(leo, "web-video-actions");
  await leo.getByRole("button", { name: "Send report" }).click();
  await expect(leo.getByText("Our team will review this video.")).toBeVisible();
  const tile = leo.getByRole("link", { name: `Video: before ${stamp}` });
  await leo.goto(`/u/${leoId}`);
  for (const tab of ["Liked", "Saved"]) {
    await leo.getByRole("tab", { name: tab }).click();
    await expect(tile).toBeVisible();
  }

  // It is the newest from an account he follows.
  await api("leo.martins", "PUT", `/users/${(await api<{ id: string }>("maya.okafor", "GET", "/users/me")).id}/follow`);
  await leo.goto("/");
  await leo.getByRole("tab", { name: "Following" }).click();
  await expect(leo.locator(".feed-card")).toContainText(`before ${stamp}`);
  await expectAccessible(leo, "web-following");

  // Its creator edits the caption, then deletes it.
  const maya = await openAs(browser, "maya.okafor", `/v/${id}`);
  await maya.getByRole("button", { name: "Edit", exact: true }).click();
  await maya.getByLabel("Caption").fill(`after ${stamp}`);
  await expectAccessible(maya, "web-edit-post");
  await maya.getByRole("button", { name: "Save", exact: true }).click();
  await expect(maya.getByText(`after ${stamp}`)).toBeVisible();
  await maya.reload();
  await expect(maya.getByText(`after ${stamp}`)).toBeVisible();
  await maya.getByRole("button", { name: "Delete", exact: true }).click();
  await maya.getByRole("button", { name: "Delete video" }).click();
  await expect(maya).toHaveURL(/\/u\//);
  await expect(maya.getByRole("tab", { name: "Videos" })).toBeVisible();
  await expect(maya.getByRole("link", { name: `Video: after ${stamp}` })).toHaveCount(0);

  // Gone for the viewer, from the page and from the lists.
  await leo.goto(`/v/${id}`);
  await expect(leo.getByText("Video not found")).toBeVisible();
  await leo.goto(`/u/${leoId}`);
  await leo.getByRole("tab", { name: "Liked" }).click();
  await expect(leo.getByText("Loading…")).toHaveCount(0);
  await expect(leo.getByRole("link", { name: new RegExp(String(stamp)) })).toHaveCount(0);
});

test("follow lists, and blocking from a profile", async ({ browser }) => {
  const mayaId = (await api<{ id: string }>("maya.okafor", "GET", "/users/me")).id;
  const leoId = (await api<{ id: string }>("leo.martins", "GET", "/users/me")).id;
  await api("leo.martins", "PUT", `/users/${mayaId}/follow`);
  try {
    const page = await openAs(browser, "leo.martins", `/u/${mayaId}`);
    await page.getByRole("link", { name: /Followers$/ }).click();
    await expect(page.getByRole("tab", { name: "Followers" })).toHaveAttribute("aria-selected", "true");
    await expect(page.getByRole("link", { name: "Leo Martins @leo.martins" })).toBeVisible();
    await expectAccessible(page, "web-followers");

    await page.goto(`/u/${mayaId}`);
    await page.getByRole("button", { name: "More" }).click();
    await page.getByRole("button", { name: "Block @maya.okafor" }).click();
    await page.getByRole("button", { name: "Block", exact: true }).click();
    await expect(page.getByText("You blocked this account.")).toBeVisible();

    await page.goto("/settings");
    await page.getByRole("button", { name: "Privacy" }).click();
    await expectAccessible(page, "web-blocked-accounts");
    await page.getByRole("button", { name: "Unblock @maya.okafor" }).click();
    await expect(page.getByRole("button", { name: "Block @maya.okafor" })).toBeVisible();
    await page.goto(`/u/${mayaId}`);
    await expect(page.getByRole("button", { name: "Follow", exact: true })).toBeVisible();
  } finally {
    // Blocking ended the follows; put the sample data back.
    await api("leo.martins", "DELETE", `/users/${mayaId}/block`);
    await api("leo.martins", "PUT", `/users/${mayaId}/follow`);
    await api("maya.okafor", "PUT", `/users/${leoId}/follow`);
  }
});
