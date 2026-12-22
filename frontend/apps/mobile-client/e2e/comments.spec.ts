import { randomUUID } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";
import { devPassword } from "../../web-client/e2e/stack";

// Comment tools, comment gifts and the password change on the phone app
// (ADR 0059 to 0061), as the sample creator maya.okafor (infra/compose/seed.sh)
// with a comment by leo.martins.
const API = process.env.LOOP_API_URL ?? "http://localhost:8080";

async function api<T>(user: string, method: string, path: string, body?: unknown): Promise<T> {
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

test("the creator answers, pins and rewards a comment, then edits and deletes their own", async ({ page }) => {
  const maya = await api<{ id: string }>("maya.okafor", "GET", "/users/me");
  const list = await api<{ items: { id: string; state: string }[] }>("maya.okafor", "GET", `/users/${maya.id}/videos?limit=50`);
  const video = list.items.find((v) => v.state === "published")!;
  expect(video, "run infra/compose/seed.sh first").toBeTruthy();
  const stamp = Date.now();
  const theirs = await api<{ id: string }>("leo.martins", "POST", `/videos/${video.id}/comments`, { body: `so good ${stamp}` });
  await api("leo.martins", "PUT", `/comments/${theirs.id}/like`);

  await signIn(page, "maya.okafor");
  // A new comment shows up in Activity and opens the video's comments.
  await go(page, "/activity?f=Comments");
  await page.getByText("commented on your video.").first().click();
  await expect(page.getByText(`so good ${stamp}`).first()).toBeVisible();
  await expect(page.getByText("Reward your best commenter")).toBeVisible();

  const more = page.getByRole("button", { name: "More for @leo.martins’s comment" }).first();
  await more.click();
  await page.getByRole("button", { name: "Pin comment" }).click();
  await expect(page.getByText("Pinned")).toBeVisible();

  // Pinned, so it leads the list.
  await page.getByRole("button", { name: "Reply to @leo.martins" }).first().click();
  await page.getByLabel("Add reply").fill(`thank you ${stamp}`);
  await page.getByRole("button", { name: "Send comment" }).click();
  await expect(page.getByText(`thank you ${stamp}`)).toBeVisible();

  await more.click();
  await page.getByRole("button", { name: /^Send a gift/ }).click();
  await page.getByRole("radio", { name: "Rose, 1 coin" }).click();
  await page.getByRole("button", { name: "Send Rose" }).click();
  await expect(page.getByText("Rose sent to @leo.martins")).toBeVisible();
  await page.getByRole("button", { name: "Done" }).click();
  await expect(page.getByText("Rose from the creator").first()).toBeVisible();

  // Their own comment: post, edit, delete.
  await page.getByLabel("Add comment").fill(`mine ${stamp}`);
  await page.getByRole("button", { name: "Send comment" }).click();
  await expect(page.getByText(`mine ${stamp}`)).toBeVisible();
  const own = page.getByRole("button", { name: "More for @maya.okafor’s comment" }).first();
  await own.click();
  await page.getByRole("button", { name: "Edit comment" }).click();
  await page.getByLabel("Edit comment").fill(`mine, edited ${stamp}`);
  await page.getByRole("button", { name: "Save comment" }).click();
  await expect(page.getByText(`mine, edited ${stamp}`)).toBeVisible();
  await expect(page.getByText(/· Edited/).first()).toBeVisible();
  await own.click();
  await page.getByRole("button", { name: "Delete comment" }).click();
  await page.getByRole("button", { name: "Delete", exact: true }).click();
  await expect(page.getByText(`mine, edited ${stamp}`)).toHaveCount(0);

  await api("leo.martins", "DELETE", `/comments/${theirs.id}`);
});

test("Settings opens the password page and says how it ended", async ({ page }) => {
  await signIn(page, "maya.okafor");
  await go(page, "/settings/account");
  // The sample creators share one password, so the test sets the same one.
  const [popup] = await Promise.all([page.waitForEvent("popup"), page.getByRole("button", { name: /^Change password/ }).click()]);
  await popup.locator("#password-new").fill(devPassword("creator"));
  await popup.locator("#password-confirm").fill(devPassword("creator"));
  await popup.locator("#kc-passwd-update-form [type=submit]").first().click();
  await expect(page.getByText("Your password was changed")).toBeVisible();
});
