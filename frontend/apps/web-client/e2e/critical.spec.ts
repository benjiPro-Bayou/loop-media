import { expect, test, type Page } from "@playwright/test";
import { devPassword, fakeVideo, publish } from "./stack";

async function signIn(page: Page, user: "creator") {
  await page.goto("/");
  await page.locator("#username").fill(user);
  await page.locator("#password").fill(devPassword(user));
  await page.locator("#kc-login").click();
  await expect(page.getByRole("tab", { name: "For You" })).toBeVisible();
}

test("creator signs in, uploads, and comments once the video is published", async ({ page }) => {
  await signIn(page, "creator");

  // W5 Upload studio
  await page.getByRole("link", { name: "Upload" }).first().click();
  await expect(page.getByText("Select a video to upload")).toBeVisible();
  await page.getByLabel("Choose a video").setInputFiles(fakeVideo());
  const caption = `end to end ${Date.now()} #loop`;
  await page.getByLabel("Description").fill(caption);
  // Post options (ADR 0045): a location and the switches go with the upload.
  await page.getByLabel("Location").fill("Addis Ababa");
  await expect(page.getByRole("switch", { name: "Allow comments" })).toHaveAttribute("aria-checked", "true");
  await page.getByRole("switch", { name: "Schedule this post" }).click();
  await expect(page.getByRole("button", { name: "Schedule" })).toBeVisible();
  await page.getByRole("switch", { name: "Schedule this post" }).click();
  await page.getByRole("button", { name: "Post" }).click();
  await expect(page.getByRole("status")).toContainText("Uploaded.");

  // W2 Video page: comments stay closed until the video is published.
  await page.getByRole("link", { name: "View video" }).click();
  await expect(page.getByText("Comments open when the video is published.")).toBeVisible();
  await expect(page.getByText("Addis Ababa")).toBeVisible();
  const videoId = page.url().split("/v/")[1]!;
  publish(videoId);
  // The player loads the HLS master playlist and thumbnail through the gateway,
  // so this also proves the page's CSP and the media route's CORS allow them.
  const media = (file: string) => page.waitForResponse((r) => r.url().includes(`/media/videos/${videoId}/`) && r.url().endsWith(file) && r.ok(), { timeout: 30_000 });
  const loaded = Promise.all([media("master.m3u8"), media("thumb.jpg")]);
  await page.reload();
  await page.locator("#username").waitFor({ timeout: 3000 }).catch(() => undefined);
  await expect(page.getByLabel(/^Video by /).first()).toHaveAttribute("poster", /thumb\.jpg$/);
  await loaded;

  const comment = `nice one ${Date.now()}`;
  await page.getByLabel("Add comment").fill(comment);
  await page.getByRole("button", { name: "Post" }).click();
  await expect(page.getByRole("list", { name: "Comments" })).toContainText(comment);

  // W1 For You is ranked (ADR 0056): the new video is among the first ones;
  // arrow down moves through the feed one video at a time.
  await page.goto("/");
  await expect(page.getByRole("article")).toBeVisible();
  const mine = page.getByRole("article").filter({ hasText: caption.split(" #")[0]! });
  for (let i = 0; i < 30 && !(await mine.isVisible()); i++) {
    await page.keyboard.press("ArrowDown");
    await page.waitForTimeout(150);
  }
  await expect(mine).toBeVisible();
});

test("security headers and a nonce-based CSP on every page", async ({ request }) => {
  const res = await request.get("/upload");
  const csp = res.headers()["content-security-policy"] ?? "";
  expect(csp).toContain("frame-ancestors 'none'");
  expect(csp).toMatch(/script-src 'self' 'nonce-[^']+' 'strict-dynamic'/);
  expect(csp).not.toContain("unsafe-eval");
  expect(res.headers()["x-content-type-options"]).toBe("nosniff");
  expect(res.headers()["x-powered-by"]).toBeUndefined();
});
