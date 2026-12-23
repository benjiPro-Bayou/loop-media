import { randomUUID } from "node:crypto";
import { expect, test, type Browser, type Page } from "@playwright/test";
import { expectAccessible } from "./a11y";
import { devPassword } from "./stack";

// Comment tools and comment gifts (ADR 0059, 0060) between two of the
// sample creators (infra/compose/seed.sh): leo.martins comments on a video
// of maya.okafor, who made it and has coins.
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

async function openAs(browser: Browser, user: User, path: string): Promise<Page> {
  const page = await (await browser.newContext()).newPage();
  await page.goto(path);
  await page.locator("#username").fill(user);
  await page.locator("#password").fill(devPassword("creator"));
  await page.locator("#kc-login").click();
  return page;
}

test("comment, edit, reply, like, pin, gift and delete", async ({ browser }) => {
  const maya = await api<{ id: string }>("maya.okafor", "GET", "/users/me");
  const videos = await api<{ items: { id: string; state: string }[] }>("maya.okafor", "GET", `/users/${maya.id}/videos?limit=50`);
  const video = videos.items.find((v) => v.state === "published")!;
  expect(video, "run infra/compose/seed.sh first").toBeTruthy();
  const stamp = Date.now();

  // The commenter: post, then fix a typo.
  const leo = await openAs(browser, "leo.martins", `/v/${video.id}`);
  await leo.getByLabel("Add comment").fill(`first try ${stamp}`);
  await leo.getByRole("button", { name: "Post", exact: true }).click();
  const mine = leo.getByRole("group", { name: "Comment by @leo.martins" }).filter({ hasText: String(stamp) });
  await expect(mine).toContainText("first try");
  await mine.getByRole("button", { name: /^More for/ }).click();
  await mine.getByRole("button", { name: "Edit" }).click();
  // While editing, the text is in the field, so the row no longer has it.
  await leo.getByLabel("Edit comment").fill(`best comment ${stamp}`);
  await leo.getByRole("button", { name: "Save", exact: true }).click();
  await expect(mine).toContainText(`best comment ${stamp}`);
  await expect(mine).toContainText("Edited");
  await mine.getByRole("button", { name: /^Like/ }).click();
  await expect(mine.getByRole("button", { name: /^Unlike/ })).toContainText("1");

  // The creator: reply, pin, and reward the comment with a gift.
  const before = (await api<{ coins: number }>("maya.okafor", "GET", "/coins/wallet")).coins;
  const page = await openAs(browser, "maya.okafor", `/v/${video.id}`);
  const theirs = page.getByRole("group", { name: "Comment by @leo.martins" }).filter({ hasText: String(stamp) });
  await expect(theirs).toBeVisible();
  await expect(page.getByRole("region", { name: "Reward your best commenter" })).toBeVisible();
  await theirs.getByRole("button", { name: /^Reply to/ }).click();
  await theirs.getByLabel(/^Reply to/).last().fill(`thank you ${stamp}`);
  await theirs.getByRole("button", { name: "Reply", exact: true }).click();
  await expect(page.getByRole("list", { name: "Replies" })).toContainText(`thank you ${stamp}`);
  await theirs.getByRole("button", { name: /^More for/ }).click();
  await theirs.getByRole("button", { name: "Pin", exact: true }).click();
  await expect(theirs).toContainText("Pinned");
  await theirs.getByRole("button", { name: /^More for/ }).click();
  await theirs.getByRole("button", { name: "Send a gift" }).click();
  await theirs.getByRole("button", { name: /^Rose/ }).click();
  await expectAccessible(page, "web-comment-gift");
  await theirs.getByRole("button", { name: "Send Rose" }).click();
  await expect(theirs).toContainText("Rose sent");
  await theirs.getByRole("button", { name: "Done" }).click();
  await expect(theirs).toContainText("Rose from the creator");
  expect((await api<{ coins: number }>("maya.okafor", "GET", "/coins/wallet")).coins).toBe(before - 1);

  // The commenter hears about both, and can delete the comment. Notices are
  // delivered in the background; the open page picks them up within 10 s.
  await leo.goto("/inbox");
  await expect(leo.getByRole("tabpanel", { name: "Activity" })).toContainText("replied to your comment.", { timeout: 20_000 });
  await expect(leo.getByRole("tabpanel", { name: "Activity" })).toContainText("sent you a Rose for your comment.", { timeout: 20_000 });
  await leo.goto(`/v/${video.id}`);
  await mine.getByRole("button", { name: /^More for/ }).click();
  await mine.getByRole("button", { name: "Delete" }).click();
  await mine.getByRole("button", { name: "Delete comment" }).click();
  await expect(mine).toHaveCount(0);
});
