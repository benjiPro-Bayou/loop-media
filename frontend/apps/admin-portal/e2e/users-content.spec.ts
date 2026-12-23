import { expect, test } from "@playwright/test";
import { expectAccessible } from "../../web-client/e2e/a11y";
import { clearStanding, devPassword, newestPublished, republish, resetOtp, staffSignIn } from "../../web-client/e2e/stack";

const API = process.env.LOOP_API_URL ?? "http://localhost:8080";

async function creator(): Promise<{ id: string; handle: string; token: string }> {
  const r = await fetch(`${API}/auth/realms/loop/protocol/openid-connect/token`, {
    method: "POST",
    body: new URLSearchParams({ grant_type: "password", client_id: "loop-dev-cli", username: "creator", password: devPassword("creator") }),
  });
  const token = ((await r.json()) as { access_token: string }).access_token;
  const me = (await (await fetch(`${API}/v1/users/me`, { headers: { Authorization: `Bearer ${token}` } })).json()) as { id: string; handle: string };
  return { ...me, token };
}

let cleanup: (() => void)[] = [];
test.afterEach(() => {
  for (const f of cleanup) f();
  cleanup = [];
});

test("moderator finds a user, restricts and reinstates the account, and takes a video down and back up", async ({ page }) => {
  const c = await creator();
  cleanup.push(() => clearStanding(c.id));
  resetOtp("staff");
  await page.goto("/");
  await staffSignIn(page, "staff");

  // 07 Users: search by handle.
  await page.getByRole("link", { name: "Users" }).click();
  await expect(page.getByRole("heading", { name: "Users" })).toBeVisible();
  await page.getByLabel("Search users").fill(c.handle);
  await page.getByLabel("Search users").press("Enter");
  await page.getByRole("link", { name: `@${c.handle}`, exact: true }).click();

  // 08 User detail: restrict for a day; posting is refused at once.
  await expect(page.getByRole("heading", { name: `@${c.handle}` })).toBeVisible();
  await page.waitForLoadState("networkidle");
  await expectAccessible(page, "admin-user");
  await page.getByRole("button", { name: "Restrict" }).click();
  await page.getByLabel("Length").selectOption("1");
  await page.getByLabel(/^Note/).fill("e2e restriction");
  await page.getByRole("button", { name: "Restrict", exact: true }).last().click();
  await expect(page.getByText("Restricted · recorded in the audit trail.")).toBeVisible();
  await expect(page.getByRole("listitem").filter({ hasText: "e2e restriction" }).first()).toBeVisible();
  const up = await fetch(`${API}/v1/videos/uploads`, {
    method: "POST",
    headers: { Authorization: `Bearer ${c.token}`, "Content-Type": "application/json", "Idempotency-Key": crypto.randomUUID() },
    body: JSON.stringify({ content_type: "video/mp4", size_bytes: 1000 }),
  });
  expect(up.status).toBe(403);
  expect(((await up.json()) as { title: string }).title).toBe("Account restricted");

  await page.getByRole("button", { name: "Reinstate" }).click();
  await page.getByLabel("Reason").fill("e2e done");
  await page.getByRole("button", { name: "Reinstate", exact: true }).last().click();
  await expect(page.getByText("Reinstated · recorded in the audit trail.")).toBeVisible();
  await expect(page.getByText("Active", { exact: true })).toBeVisible();

  // 09 Content: take the creator's newest video down, then restore it.
  const video = newestPublished(c.id);
  expect(video, "the creator needs a processed, published video (critical.spec publishes one)").not.toBeNull();
  cleanup.push(() => republish(video!));
  // The video's own files must go and come back with it.
  const watch = await fetch(`${API}/v1/videos/${video}`, { headers: { Authorization: `Bearer ${c.token}` } });
  const { hls_url } = ((await watch.json()) as { playback: { hls_url: string } }).playback;
  const served = async () => (await fetch(hls_url)).status;
  expect(await served()).toBe(200);
  await page.getByRole("link", { name: "Content" }).click();
  await expect(page.getByRole("heading", { name: "Content" })).toBeVisible();
  await page.getByLabel("Search videos").fill(video!);
  await page.getByLabel("Search videos").press("Enter");
  await expect(page.getByRole("row")).toHaveCount(2);
  await page.getByRole("button", { name: /^Review / }).click();
  // Grave reasons add a strike by default (ADR 0022); spam does not, and the creator is a shared dev user.
  await expect(page.getByLabel(/Add a strike/)).toBeChecked();
  await page.getByLabel("Reason").selectOption("Spam or scams");
  await expect(page.getByLabel(/Add a strike/)).not.toBeChecked();
  await page.getByRole("button", { name: "Take down" }).click();
  await expect(page.getByText("Video taken down · recorded in the audit trail.")).toBeVisible();
  await expect(page.getByRole("cell", { name: "Removed" })).toBeVisible();
  const gone = await fetch(`${API}/v1/videos/${video}`, { headers: { Authorization: `Bearer ${c.token}` } });
  expect(((await gone.json()) as { state: string }).state).toBe("removed");
  await expect.poll(served).toBe(404);
  await page.waitForLoadState("networkidle");
  await expectAccessible(page, "admin-content");

  await page.getByRole("button", { name: /^Review / }).click();
  await page.getByLabel("Reason").fill("e2e restore");
  await page.getByRole("button", { name: "Restore video" }).click();
  await expect(page.getByRole("cell", { name: "Published" })).toBeVisible();
  await expect.poll(served).toBe(200);
});

test("moderator removes a profile photo", async ({ page }) => {
  const c = await creator();
  const auth = { Authorization: `Bearer ${c.token}` };
  resetOtp("staff");
  await page.goto("/");
  await staffSignIn(page, "staff");
  const png = await page.evaluate(() => {
    const canvas = document.createElement("canvas");
    canvas.width = canvas.height = 64;
    canvas.getContext("2d")!.fillRect(0, 0, 64, 64);
    return canvas.toDataURL("image/png").split(",")[1]!;
  });
  const put = await fetch(`${API}/v1/users/me/photo`, { method: "PUT", headers: { ...auth, "Content-Type": "image/png" }, body: Buffer.from(png, "base64") });
  expect(put.status).toBe(200);

  await page.getByRole("link", { name: "Users" }).click();
  await page.getByLabel("Search users").fill(c.handle);
  await page.getByLabel("Search users").press("Enter");
  await page.getByRole("link", { name: `@${c.handle}`, exact: true }).click();
  await page.getByRole("button", { name: "Remove profile photo" }).click();
  await page.getByLabel("Reason").selectOption("Spam or scams");
  await expectAccessible(page, "admin-remove-photo");
  await page.getByRole("button", { name: "Remove photo", exact: true }).click();
  await expect(page.getByRole("button", { name: "Remove profile photo" })).toHaveCount(0);
  const me = (await (await fetch(`${API}/v1/users/me`, { headers: auth })).json()) as { photo_url?: string };
  expect(me.photo_url).toBeUndefined();
});
