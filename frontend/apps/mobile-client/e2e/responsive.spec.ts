import { expect, test, type Page } from "@playwright/test";
import { expectAccessible } from "../../web-client/e2e/a11y";
import { devPassword } from "../../web-client/e2e/stack";

// The app on a small phone, a large phone and a tablet (the web build
// stands in for the native app). On a tablet the app keeps a phone-width
// column in the middle. Screenshots go to test-results/responsive/.
const sizes = [
  { name: "small-phone", width: 360, height: 640 },
  { name: "phone", width: 412, height: 915 },
  { name: "tablet", width: 820, height: 1180 },
] as const;

async function noSidewaysScroll(page: Page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
  expect(overflow, "page scrolls sideways").toBeLessThanOrEqual(0);
}

test("welcome and feed fit small phones, large phones and tablets", async ({ page }) => {
  for (const s of sizes) {
    await page.setViewportSize({ width: s.width, height: s.height });
    await page.goto("/");
    await expect(page.getByRole("button", { name: "Use phone or email" })).toBeVisible();
    await expect(page.getByRole("button", { name: /^Server: .*Change$/ })).toBeVisible();
    await noSidewaysScroll(page);
    await page.screenshot({ path: `test-results/responsive/mobile-welcome-${s.name}.png` });
    await expectAccessible(page, `mobile-welcome-${s.name}`);
  }

  const [popup] = await Promise.all([page.waitForEvent("popup"), page.getByRole("button", { name: "Log in" }).click()]);
  const form = await popup.locator("#username").waitFor({ timeout: 10_000 }).then(() => true, () => false);
  if (form) {
    await popup.locator("#username").fill("creator");
    await popup.locator("#password").fill(devPassword("creator"));
    await popup.locator("#kc-login").click();
  }
  await expect(page.getByRole("tab", { name: "For You" })).toBeVisible();
  for (const s of sizes) {
    await page.setViewportSize({ width: s.width, height: s.height });
    await page.waitForTimeout(400);
    await noSidewaysScroll(page);
    await page.screenshot({ path: `test-results/responsive/mobile-feed-${s.name}.png` });
    await expectAccessible(page, `mobile-feed-${s.name}`);
  }
});

test("a tester can point the app at another server", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("button", { name: /^Server: .*Change$/ }).click();
  const field = page.getByLabel("Loop server address");
  await field.fill("not a url ::");
  await page.getByRole("button", { name: "Save" }).click();
  await expect(page.getByText("Enter an address like")).toBeVisible();
  await field.fill("http://localhost:8080/");
  await page.getByRole("button", { name: "Save" }).click();
  await expect(page.getByRole("button", { name: /^Server: http:\/\/localhost:8080\s*Change$/ })).toBeVisible();
});

// Every screen of the app (screens 01 to 22, G1 and G4 to G9, R3 to R5) on
// a small phone and a tablet: no sideways scrolling and no accessibility
// violations. Screens are opened in-app (history navigation) because the
// web build keeps the sign-in in memory only.
const screens = [
  "/discover", "/search?q=pasta", "/inbox", "/requests", "/activity", "/dm/theo", "/me", "/u/00000000-0000-0000-0000-000000000000",
  "/camera", "/edit", "/post", "/interests", "/live/preview", "/go-live", "/duet", "/analytics",
  "/settings", "/settings/account", "/settings/privacy", "/settings/security", "/settings/notifications", "/settings/content", "/settings/screen-time",
  "/report?reason=Spam%20or%20scams&creator=someone", "/report/done?creator=someone", "/reports",
  "/settings/profile", "/settings/family", "/sound/00000000-0000-0000-0000-000000000000", "/playlist/00000000-0000-0000-0000-000000000000", "/watch",
];

test("every screen fits small phones and tablets and passes accessibility checks", async ({ page }) => {
  test.setTimeout(240_000);
  await page.goto("/");
  await page.getByRole("button", { name: "Use phone or email" }).click();
  await expect(page.getByRole("heading", { name: "Sign up" })).toBeVisible();
  await expectAccessible(page, "mobile-signup");
  await page.getByRole("button", { name: "Back" }).click();
  const [popup] = await Promise.all([page.waitForEvent("popup"), page.getByRole("button", { name: "Log in" }).click()]);
  if (await popup.locator("#username").waitFor({ timeout: 10_000 }).then(() => true, () => false)) {
    await popup.locator("#username").fill("creator");
    await popup.locator("#password").fill(devPassword("creator"));
    await popup.locator("#kc-login").click();
  }
  await expect(page.getByRole("tab", { name: "For You" })).toBeVisible();
  for (const s of [sizes[0], sizes[2]]) {
    await page.setViewportSize({ width: s.width, height: s.height });
    for (const path of screens) {
      await page.evaluate((to) => {
        window.history.pushState({}, "", to);
        window.dispatchEvent(new PopStateEvent("popstate"));
      }, path);
      await expect(page).toHaveURL(new RegExp(path.split("?")[0]!.replace(/[/.]/g, "\\$&")));
      await page.waitForTimeout(300);
      await noSidewaysScroll(page);
      const name = `mobile${path.replace(/[^a-z0-9]+/gi, "-").replace(/-$/, "")}-${s.name}`;
      await page.screenshot({ path: `test-results/responsive/${name}.png` });
      await expectAccessible(page, name);
    }
  }
});

test("sign-up phone field has a searchable country code picker", async ({ page }) => {
  await page.setViewportSize({ width: sizes[0].width, height: sizes[0].height });
  await page.goto("/signup");
  await page.getByRole("tab", { name: "Phone" }).click();
  await expect(page.getByRole("button", { name: "Country code Ethiopia +251" })).toBeVisible();
  await expectAccessible(page, "mobile-signup-phone");
  await page.getByRole("button", { name: "Country code Ethiopia +251" }).click();
  await page.getByPlaceholder("Search country or code").fill("ken");
  // React Native Web gives the sheet role=dialog once its slide-in ends.
  await expect(page.getByRole("dialog")).toBeVisible();
  await page.screenshot({ path: "test-results/responsive/mobile-country-code.png" });
  await expectAccessible(page, "mobile-country-code");
  await page.getByRole("button", { name: "Kenya +254" }).click();
  await expect(page.getByRole("button", { name: "Country code Kenya +254" })).toBeVisible();
  await page.getByLabel("Phone number").fill("+251 911 234 567");
  await expect(page.getByRole("button", { name: "Country code Ethiopia +251" })).toBeVisible();
  await expect(page.getByLabel("Phone number")).toHaveValue("911234567");
  await noSidewaysScroll(page);
});
