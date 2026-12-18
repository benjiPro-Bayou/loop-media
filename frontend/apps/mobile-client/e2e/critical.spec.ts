import { expect, test, type Page } from "@playwright/test";
import { devPassword, fakeVideo, publish } from "../../web-client/e2e/stack";

async function signIn(page: Page) {
  await page.goto("/");
  await expect(page.getByText("Short videos from people worth watching.")).toBeVisible();
  const [popup] = await Promise.all([page.waitForEvent("popup"), page.getByRole("button", { name: "Log in" }).click()]);
  // With a live Keycloak session the popup closes on its own.
  const form = await popup.locator("#username").waitFor({ timeout: 10_000 }).then(() => true, () => false);
  if (form) {
    await popup.locator("#username").fill("creator");
    await popup.locator("#password").fill(devPassword("creator"));
    await popup.locator("#kc-login").click();
  }
  await expect(page.getByRole("tab", { name: "For You" })).toBeVisible();
}

test("creator signs in, posts a video, and comments on it once published", async ({ page }) => {
  await signIn(page);

  // 12 Post composer
  await page.getByRole("button", { name: "Post a video" }).click();
  await page.getByRole("button", { name: "Upload" }).click();
  const caption = `mobile e2e ${Date.now()} #loop`;
  await page.getByLabel("Description").fill(caption);
  const [chooser] = await Promise.all([page.waitForEvent("filechooser"), page.getByRole("button", { name: "Select a video" }).click()]);
  await chooser.setFiles(fakeVideo("loop-mobile-e2e.mp4"));
  await expect(page.getByText("loop-mobile-e2e.mp4")).toBeVisible();
  const [started] = await Promise.all([
    page.waitForResponse((r) => r.url().endsWith("/v1/videos/uploads") && r.request().method() === "POST"),
    page.getByRole("button", { name: "Post", exact: true }).click(),
  ]);
  const { video_id } = (await started.json()) as { video_id: string };
  await expect(page.getByText("Uploaded.")).toBeVisible();
  publish(video_id);

  // 04 Feed: For You is ranked (ADR 0056); the new video is in it.
  await page.getByRole("button", { name: "Back to feed" }).click();
  await page.reload();
  await expect(page.getByRole("tab", { name: "For You" })).toBeVisible().catch(() => undefined);
  if (await page.getByRole("button", { name: "Log in" }).isVisible()) await signIn(page);
  await expect(page.getByText(caption.split(" #")[0]!).first()).toBeAttached();
  const slide = page.getByLabel(/^Video by /).filter({ hasText: caption.split(" #")[0]! }).first();
  await slide.scrollIntoViewIfNeeded();

  // 05 Comments sheet
  await slide.getByRole("button", { name: "Comments" }).click();
  await expect(page.getByText("No comments yet. Start the conversation.")).toBeVisible();
  const comment = `nice one ${Date.now()}`;
  await page.getByLabel("Add comment").fill(comment);
  await page.getByRole("button", { name: "Send comment" }).click();
  await expect(page.getByText(comment)).toBeVisible();

  await page.getByRole("button", { name: "Close", exact: true }).last().click();

  // Like: stored by the server, so the count includes it.
  await slide.getByRole("button", { name: /^Like/ }).click();
  await expect(slide.getByRole("button", { name: "Unlike, 1" })).toBeVisible();

  // R3 Report: sent to the moderation API and listed in My reports.
  await page.evaluate((id) => {
    window.history.pushState({}, "", `/report?reason=Spam%20or%20scams&creator=me&video=${id}`);
    window.dispatchEvent(new PopStateEvent("popstate"));
  }, video_id);
  await page.getByLabel("Details").fill("mobile e2e report");
  await page.getByRole("button", { name: "Submit report" }).click();
  await expect(page.getByText("Thanks for reporting")).toBeVisible();
  await page.getByRole("button", { name: "View my reports" }).click();
  await expect(page.getByText("Spam or scams").first()).toBeVisible();
});

test("creator edits their bio and link, and finds Discover, sound and LIVE search", async ({ page }) => {
  await signIn(page);
  await page.getByRole("button", { name: "Me", exact: true }).click();
  await page.getByRole("button", { name: "Edit profile" }).click();
  const bio = `one-pan dinners ${Date.now() % 100000}`;
  await page.getByLabel("Bio").fill(bio);
  await page.getByLabel("Link", { exact: true }).fill("loop.example/book");
  await page.getByRole("button", { name: "Save" }).click();
  // The edit screen keeps its field: look for the profile text, not the textarea.
  await expect(page.getByText(bio).and(page.locator("div"))).toBeVisible();
  await expect(page.getByRole("link", { name: /loop\.example\/book/ })).toBeVisible();

  // A playlist from the profile.
  await page.getByRole("button", { name: "New playlist" }).click();
  await page.getByLabel("Playlist name").fill(`Weeknight ${Date.now() % 1000}`);
  await page.getByRole("button", { name: "Create" }).click();
  await expect(page.getByRole("button", { name: "Add videos" })).toBeVisible();

  // Discover and search tabs answer from the server.
  await page.getByRole("button", { name: "Back" }).click();
  await page.getByRole("button", { name: "Discover" }).click();
  await expect(page.getByText(/Trending hashtag|Trending sound|No trends this week/).first()).toBeVisible();
  await page.getByRole("search", { name: "Search" }).click();
  // The Discover row (role search) stays mounted under the search screen.
  const field = page.getByPlaceholder("Search", { exact: true });
  await field.fill("original sound");
  await field.press("Enter");
  await page.getByRole("tab", { name: "Sounds" }).click();
  // Discover (hidden under this screen) also lists "original sound" rows.
  await expect(page.getByText(/original sound|No sounds for/).filter({ visible: true }).first()).toBeVisible();
  await page.getByRole("tab", { name: "LIVE" }).click();
  await expect(page.getByText(/No one is LIVE for this search|watching/).filter({ visible: true }).first()).toBeVisible();
});

test("settings follow the account and family pairing makes a code", async ({ page }) => {
  await signIn(page);
  // In-app navigation: on the web the session lives in memory, so a reload
  // would sign out.
  await page.getByRole("button", { name: "Me", exact: true }).click();
  await page.getByRole("button", { name: "Settings and privacy" }).click();
  await page.getByRole("button", { name: /^Privacy/ }).click();
  const priv = page.getByRole("switch", { name: "Private account" });
  const was = await priv.isChecked();
  // Saved on the server: the PUT answers with the stored settings.
  const saved = page.waitForResponse((r) => r.url().endsWith("/v1/settings") && r.request().method() === "PUT");
  await priv.click();
  expect((await (await saved).json()).settings.privacy.private_account).toBe(!was);
  await expect(priv).toBeChecked({ checked: !was });
  const restored = page.waitForResponse((r) => r.url().endsWith("/v1/settings") && r.request().method() === "PUT");
  await priv.click();
  expect((await (await restored).json()).settings.privacy.private_account).toBe(was);

  await page.goBack();
  await page.getByRole("button", { name: /^Screen time/ }).click();
  await expect(page.getByText(/Daily average/)).toBeVisible();
  await page.getByRole("button", { name: /Family pairing|Managed by a parent/ }).click();
  await page.getByRole("button", { name: "Get a pairing code" }).click();
  await expect(page.getByText(/^[A-Z2-9]{4}-[A-Z2-9]{4}$/)).toBeVisible();
});
