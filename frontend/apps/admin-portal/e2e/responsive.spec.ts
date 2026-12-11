import { expect, test } from "@playwright/test";
import { expectAccessible } from "../../web-client/e2e/a11y";
import { resetOtp, seedDeadLetter, staffSignIn } from "../../web-client/e2e/stack";

// The portal at phone, tablet and desktop widths: the page never scrolls
// sideways (wide tables scroll inside their card). Screenshots go to
// test-results/responsive/ for review.
const sizes = [
  { name: "phone", width: 390, height: 844 },
  { name: "tablet", width: 820, height: 1180 },
  { name: "desktop", width: 1440, height: 900 },
] as const;

test("Connectors fits phone, tablet and desktop", async ({ page }) => {
  resetOtp("admin");
  await page.goto("/");
  await staffSignIn(page, "admin");
  await expect(page.getByRole("heading", { name: "Connectors" })).toBeVisible();
  for (const s of sizes) {
    await page.setViewportSize({ width: s.width, height: s.height });
    await page.waitForLoadState("networkidle");
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
    expect(overflow, `page scrolls sideways at ${s.name} width`).toBeLessThanOrEqual(0);
    await page.screenshot({ path: `test-results/responsive/admin-portal-${s.name}.png`, fullPage: true });
    await expectAccessible(page, `${"admin-portal"}-${s.name}`);
  }
});

test("Logs fits phone, tablet and desktop", async ({ page }) => {
  resetOtp("admin");
  await page.goto("/");
  await staffSignIn(page, "admin");
  await page.getByRole("link", { name: "Logs" }).click();
  await expect(page.getByRole("heading", { name: "Logs" })).toBeVisible();
  for (const s of sizes) {
    await page.setViewportSize({ width: s.width, height: s.height });
    await page.waitForLoadState("networkidle");
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
    expect(overflow, `logs scrolls sideways at ${s.name} width`).toBeLessThanOrEqual(0);
    await page.screenshot({ path: `test-results/responsive/admin-logs-${s.name}.png`, fullPage: true });
    await expectAccessible(page, `admin-logs-${s.name}`);
  }
});

test("Dead letters fits phone, tablet and desktop", async ({ page }) => {
  seedDeadLetter();
  resetOtp("admin");
  await page.goto("/");
  await staffSignIn(page, "admin");
  await page.getByRole("link", { name: "Dead letters" }).click();
  await expect(page.getByRole("heading", { name: "Dead letters" })).toBeVisible();
  for (const s of sizes) {
    await page.setViewportSize({ width: s.width, height: s.height });
    await page.waitForLoadState("networkidle");
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
    expect(overflow, `dead letters scrolls sideways at ${s.name} width`).toBeLessThanOrEqual(0);
    await page.screenshot({ path: `test-results/responsive/admin-dead-letters-${s.name}.png`, fullPage: true });
    await expectAccessible(page, `admin-dead-letters-${s.name}`);
  }
});

test("Roles & access fits phone, tablet and desktop", async ({ page }) => {
  resetOtp("admin");
  await page.goto("/");
  await staffSignIn(page, "admin");
  await page.getByRole("link", { name: "Roles & access" }).click();
  await expect(page.getByRole("heading", { name: "Roles & access" })).toBeVisible();
  for (const tab of ["Permission matrix", "SSO & security"]) {
    await page.getByRole("tab", { name: tab }).click();
    for (const s of sizes) {
      await page.setViewportSize({ width: s.width, height: s.height });
      await page.waitForLoadState("networkidle");
      const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
      expect(overflow, `${tab} scrolls sideways at ${s.name} width`).toBeLessThanOrEqual(0);
      await page.screenshot({ path: `test-results/responsive/admin-roles-${tab.split(" ")[0]!.toLowerCase()}-${s.name}.png`, fullPage: true });
      await expectAccessible(page, `admin-roles-${s.name}`);
    }
  }
});

test("Users, user detail, Content, Rules and Appeals fit phone, tablet and desktop", async ({ page }) => {
  resetOtp("staff");
  await page.goto("/");
  await staffSignIn(page, "staff");
  const pages: [string, () => Promise<void>][] = [
    ["users", async () => {
      await page.getByRole("link", { name: "Users" }).click();
      await expect(page.getByRole("heading", { name: "Users" })).toBeVisible();
    }],
    ["user", async () => {
      await page.getByRole("table").getByRole("link").first().click();
      await expect(page.getByRole("heading", { name: "Account" })).toBeVisible();
    }],
    ["content", async () => {
      await page.getByRole("link", { name: "Content" }).click();
      await expect(page.getByRole("heading", { name: "Content" })).toBeVisible();
    }],
    ["rules", async () => {
      await page.getByRole("link", { name: "Rules & filters" }).click();
      await expect(page.getByRole("heading", { name: "Rules & filters" })).toBeVisible();
    }],
    ["appeals", async () => {
      await page.getByRole("link", { name: "Appeals" }).click();
      await expect(page.getByRole("heading", { name: "Appeals" })).toBeVisible();
    }],
  ];
  for (const [name, open] of pages) {
    await page.setViewportSize({ width: 1440, height: 900 });
    await open();
    for (const s of sizes) {
      await page.setViewportSize({ width: s.width, height: s.height });
      await page.waitForLoadState("networkidle");
      const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
      expect(overflow, `${name} scrolls sideways at ${s.name} width`).toBeLessThanOrEqual(0);
      await page.screenshot({ path: `test-results/responsive/admin-${name}-${s.name}.png`, fullPage: true });
      await expectAccessible(page, `admin-${name}-${s.name}`);
    }
  }
});
