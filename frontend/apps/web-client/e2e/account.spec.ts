import { expect, test, type Page } from "@playwright/test";
import { expectAccessible } from "./a11y";
import { devPassword } from "./stack";

// Web client pages that match the phone app: search, profile, inbox,
// settings stored on the server, coins, and the sign-up hand-off.
async function signIn(page: Page, path = "/") {
  await page.goto(path);
  await page.locator("#username").fill("creator");
  await page.locator("#password").fill(devPassword("creator"));
  await page.locator("#kc-login").click();
}

test("profile, search, inbox, settings and coins on the web", async ({ page }) => {
  await signIn(page);
  await expect(page.getByRole("tab", { name: "For You" })).toBeVisible();

  // Own profile: edit the bio from the web.
  // The name carries the handle once the account has loaded (before that
  // the link goes to settings).
  await page.getByRole("link", { name: /^Your profile, @/ }).click();
  await page.getByRole("button", { name: "Edit profile" }).click();
  const bio = `web bio ${Date.now() % 100000}`;
  await page.getByLabel("Bio").fill(bio);
  await page.getByRole("button", { name: "Save" }).click();
  await expect(page.getByText(bio)).toBeVisible();
  await expectAccessible(page, "web-profile");

  // Search from the top bar.
  await page.getByRole("searchbox", { name: "Search Loop" }).fill("creator");
  await page.getByRole("searchbox", { name: "Search Loop" }).press("Enter");
  await expect(page.getByRole("heading", { name: /Results for/ })).toBeVisible();
  await page.getByRole("tab", { name: "Users" }).click();
  await expect(page.getByRole("tabpanel", { name: "Users" })).toBeVisible();
  await expectAccessible(page, "web-search");

  // Inbox: activity, messages and requests.
  await page.getByRole("link", { name: "Inbox" }).first().click();
  await expect(page.getByRole("tab", { name: "Activity" })).toBeVisible();
  await page.getByRole("tab", { name: "Messages" }).click();
  await expectAccessible(page, "web-inbox");

  // Settings are stored on the server: a change survives a reload.
  await page.goto("/settings");
  await page.getByRole("button", { name: "Notifications" }).click();
  const weekly = page.getByRole("switch", { name: "Weekly summary" });
  const was = (await weekly.getAttribute("aria-checked")) === "true";
  const saved = page.waitForResponse((r) => r.url().endsWith("/v1/settings") && r.request().method() === "PUT");
  await weekly.click();
  await saved;
  await page.reload();
  await page.getByRole("button", { name: "Notifications" }).click();
  await expect(page.getByRole("switch", { name: "Weekly summary" })).toHaveAttribute("aria-checked", String(!was));
  const back = page.waitForResponse((r) => r.url().endsWith("/v1/settings") && r.request().method() === "PUT");
  await page.getByRole("switch", { name: "Weekly summary" }).click();
  await back;
  await expectAccessible(page, "web-settings");

  // Coins: balance and packs.
  await page.goto("/coins");
  await expect(page.getByText("Your balance")).toBeVisible();
  await expect(page.getByRole("button", { name: /^Buy \d+ coins/ }).first()).toBeVisible();
  await expectAccessible(page, "web-coins");
});

test("sign up opens Keycloak's registration form", async ({ page }) => {
  await page.goto("/signup");
  await expect(page).toHaveURL(/registrations|prompt=create/);
  await expect(page.locator("#email")).toBeVisible();
});
