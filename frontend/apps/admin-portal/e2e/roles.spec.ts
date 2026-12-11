import { expect, test } from "@playwright/test";
import { expectAccessible } from "../../web-client/e2e/a11y";
import { resetOtp, staffSignIn } from "../../web-client/e2e/stack";

// Admin 13 Roles & access against the real Keycloak: core-api changes
// realm roles through the core-api-directory service account.
test("admin grants and removes roles; sensitive roles wait for a second admin", async ({ page }) => {
  resetOtp("admin");
  await page.goto("/");
  await staffSignIn(page, "admin");
  await page.getByRole("link", { name: "Roles & access" }).click();
  await expect(page.getByRole("heading", { name: "Roles & access" })).toBeVisible();

  const matrix = page.getByRole("region", { name: "Permission matrix" });
  await expect(matrix.getByRole("rowheader", { name: /^Moderator/ })).toBeVisible();
  await expect(matrix.getByRole("img", { name: "Rules and filters: Full access" })).toHaveCount(1);
  await page.waitForLoadState("networkidle");
  await expectAccessible(page, "admin-roles-matrix");

  // Leftovers from an earlier run: reject pending requests for the user.
  const listed = page.waitForResponse((r) => r.url().includes("/admin/access-requests?"));
  await page.getByRole("tab", { name: /Access requests/ }).click();
  await listed;
  const pending = page.getByRole("region", { name: "Access requests" });
  const leftover = pending.getByRole("button", { name: /^Reject .* for finance-approver$/ });
  while ((await leftover.count()) > 0) {
    const n = await leftover.count();
    await leftover.first().click();
    await expect(leftover).toHaveCount(n - 1);
  }

  // A plain role is granted at once.
  const grant = async (role: string, reason: string) => {
    await page.getByRole("button", { name: "Grant a role" }).click();
    await page.getByLabel("Username").fill("finance-approver");
    await page.getByRole("combobox", { name: "Role", exact: true }).selectOption({ label: role });
    await page.getByLabel("Reason").fill(reason);
    await page.getByRole("button", { name: "Grant", exact: true }).click();
  };
  await page.getByRole("tab", { name: /^Staff/ }).click();
  await page.getByLabel("Search staff").fill("finance-approver");
  const staff = page.getByRole("region", { name: "Staff" });
  await expect(staff.getByRole("cell", { name: /^finance-approver finance-approver@/ })).toBeVisible();
  for (const extra of ["Ads ops", "Moderator", "Admin"]) {
    const pill = staff.getByRole("button", { name: `Remove ${extra} from finance-approver` });
    if (await pill.isVisible()) {
      await pill.click();
      await page.getByLabel("Reason").fill("e2e cleanup");
      await page.getByRole("button", { name: "Remove role" }).click();
      await expect(pill).toHaveCount(0);
    }
  }
  await grant("Ads ops", "e2e: covers campaign review");
  await expect(page.getByRole("status")).toContainText("finance-approver now has Ads ops");
  await page.getByRole("button", { name: "Done" }).click();
  await page.getByLabel("Search staff").fill("finance-approve");
  await expect(staff.getByRole("button", { name: "Remove Ads ops from finance-approver" })).toBeVisible();
  await expectAccessible(page, "admin-roles-staff");

  // Removing it signs them out and drops the pill.
  await staff.getByRole("button", { name: "Remove Ads ops from finance-approver" }).click();
  await page.getByLabel("Reason").fill("e2e: back to finance only");
  await page.getByRole("button", { name: "Remove role" }).click();
  await expect(staff.getByRole("button", { name: "Remove Ads ops from finance-approver" })).toHaveCount(0);
  await expect(staff.getByRole("button", { name: "Remove Finance from finance-approver" })).toBeVisible();

  // Admin is sensitive: a request, which the asking admin may only reject.
  await grant("Admin (needs a second admin)", "e2e: on-call cover");
  await expect(page.getByRole("status")).toContainText("waiting for a second administrator");
  await page.getByRole("button", { name: "Done" }).click();
  await page.getByRole("tab", { name: /Access requests/ }).click();
  await pending.getByRole("button", { name: "Approve Admin for finance-approver" }).click();
  await expect(page.getByRole("alert")).toContainText("cannot approve");
  await pending.getByRole("button", { name: "Reject Admin for finance-approver" }).click();
  await expect(pending.getByRole("button", { name: "Reject Admin for finance-approver" })).toHaveCount(0);

  await page.getByRole("tab", { name: "SSO & security" }).click();
  await expect(page.getByText("Single use, rotated")).toBeVisible();
  const sw = page.getByRole("switch", { name: "Grayscale + blur by default" });
  await expect(sw).toHaveAttribute("aria-checked", "true");
  await page.waitForLoadState("networkidle");
  await expectAccessible(page, "admin-roles-security");
});
