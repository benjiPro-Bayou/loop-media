import { expect, test } from "@playwright/test";
import { expectAccessible } from "../../web-client/e2e/a11y";
import { devPassword, resetOtp, staffSignIn } from "../../web-client/e2e/stack";

const API = process.env.LOOP_API_URL ?? "http://localhost:8080";

/** In-app navigation: a reload would sign in again (tokens live in memory only). */
async function go(page: import("@playwright/test").Page, to: string) {
  await page.evaluate((path) => {
    window.history.pushState({}, "", path);
    window.dispatchEvent(new PopStateEvent("popstate"));
  }, to);
}

/** A creator's access token (development password grant, as the smoke test uses). */
async function creatorToken(): Promise<{ token: string; sub: string }> {
  const r = await fetch(`${API}/auth/realms/loop/protocol/openid-connect/token`, {
    method: "POST",
    body: new URLSearchParams({ grant_type: "password", client_id: "loop-dev-cli", username: "creator", password: devPassword("creator") }),
  });
  if (!r.ok) throw new Error(`creator sign-in: ${r.status}`);
  const token = ((await r.json()) as { access_token: string }).access_token;
  const sub = JSON.parse(Buffer.from(token.split(".")[1]!, "base64url").toString()).sub as string;
  return { token, sub };
}

/** Files a report as the creator on someone else's published video; returns the report ID. */
async function fileReport(): Promise<string> {
  const { token, sub } = await creatorToken();
  const h = { Authorization: `Bearer ${token}`, "Content-Type": "application/json" };
  const feed = (await (await fetch(`${API}/v1/feed?limit=50`, { headers: h })).json()) as { items: { id: string; creator_id: string }[] };
  const v = feed.items.find((x) => x.creator_id !== sub);
  if (!v) throw new Error("no published video by another user: run infra/compose/seed.sh");
  const r = await fetch(`${API}/v1/reports`, {
    method: "POST",
    headers: { ...h, "Idempotency-Key": crypto.randomUUID() },
    body: JSON.stringify({ target_type: "video", target_id: v.id, reason: "Spam or scams", sub_reason: "Fake giveaway", details: `e2e ${Date.now()}` }),
  });
  if (!r.ok) throw new Error(`report: ${r.status} ${await r.text()}`);
  return ((await r.json()) as { id: string }).id;
}

test("moderator reviews a report from the overview to a decision, and admin-only pages stay hidden", async ({ page }) => {
  const id = await fileReport();
  resetOtp("staff");
  await page.goto("/");
  await staffSignIn(page, "staff");

  // 01 Overview
  await expect(page.getByRole("heading", { name: "Overview" })).toBeVisible();
  await expect(page.getByText("Open reports")).toBeVisible();
  // Incidents and system health (ADR 0043).
  await expect(page.getByRole("heading", { name: "Incidents" })).toBeVisible();
  await expect(page.getByRole("row", { name: /database Up/ })).toBeVisible();
  await page.waitForLoadState("networkidle");
  await expectAccessible(page, "admin-overview");
  await expect(page.getByRole("link", { name: "Connectors" })).toHaveCount(0); // staff is not an admin

  // 02 Abuse reports
  await page.getByRole("link", { name: "Abuse reports" }).click();
  await expect(page.getByRole("heading", { name: "Abuse reports" })).toBeVisible();
  const link = page.getByRole("link", { name: `R-${id.slice(0, 6)}` });
  await expect(link).toBeVisible();
  await expectAccessible(page, "admin-reports");

  // 03 Case review
  await link.click();
  await expect(page.getByRole("heading", { name: /Case review/ })).toBeVisible();
  await expect(page.getByRole("region", { name: "Reported content" })).toBeVisible();
  await expect(page.getByLabel("Reported video")).toHaveAttribute("poster", /thumb\.jpg$/);
  await expect(page.getByText("This report")).toBeVisible();
  await page.waitForLoadState("networkidle");
  await expectAccessible(page, "admin-case");
  await page.getByLabel(/No violation/).check();
  await page.getByLabel(/^Note/).fill("Not a scam: e2e check");
  await page.getByRole("button", { name: "Close as no violation" }).click();

  // The decision is recorded: reopening the case shows it.
  await go(page, `/reports/${id}`);
  await expect(page.getByText("Not a scam: e2e check")).toBeVisible({ timeout: 15_000 });

  // Admin-only routes send a moderator home.
  await go(page, "/audit");
  await expect(page.getByRole("heading", { name: "Overview" })).toBeVisible();
});

test("moderator reads a reported comment with its earlier text and removes it", async ({ page }) => {
  // The creator writes a comment and edits it; someone else reports it.
  const as = async (username: string) => {
    const r = await fetch(`${API}/auth/realms/loop/protocol/openid-connect/token`, {
      method: "POST",
      body: new URLSearchParams({ grant_type: "password", client_id: "loop-dev-cli", username, password: devPassword("creator") }),
    });
    const { access_token } = (await r.json()) as { access_token: string };
    return async <T,>(method: string, path: string, body?: unknown): Promise<T> => {
      const res = await fetch(`${API}/v1${path}`, {
        method,
        headers: { Authorization: `Bearer ${access_token}`, "Content-Type": "application/json", "Idempotency-Key": crypto.randomUUID() },
        ...(body ? { body: JSON.stringify(body) } : {}),
      });
      if (!res.ok) throw new Error(`${method} ${path}: ${res.status} ${await res.text()}`);
      return (await res.json()) as T;
    };
  };
  const author = await as("creator");
  const stamp = Date.now();
  const feed = await author<{ items: { id: string }[] }>("GET", "/feed?limit=1");
  const comment = await author<{ id: string }>("POST", `/videos/${feed.items[0]!.id}/comments`, { body: `before ${stamp}` });
  await author("PATCH", `/comments/${comment.id}`, { body: `after ${stamp}` });
  const reporter = await as("leo.martins");
  const report = await reporter<{ id: string }>("POST", "/reports", { target_type: "comment", target_id: comment.id, reason: "Harassment or bullying" });

  resetOtp("staff");
  await page.goto("/");
  await staffSignIn(page, "staff");
  await go(page, `/reports/${report.id}`);
  const content = page.getByRole("region", { name: "Reported content" });
  await expect(content).toContainText(`after ${stamp}`);
  await content.getByText("Edited 1 time").click();
  await expect(content).toContainText(`before ${stamp}`);
  await expectAccessible(page, "admin-case-comment");
  await page.getByRole("button", { name: "Remove comment" }).click();
  await go(page, `/reports/${report.id}`);
  await expect(content).toContainText("deleted", { timeout: 15_000 });
});

test("admin reads the audit trail and filters it by action", async ({ page }) => {
  resetOtp("admin");
  await page.goto("/");
  await staffSignIn(page, "admin");
  await expect(page.getByRole("heading", { name: "Connectors" })).toBeVisible();
  await page.getByRole("link", { name: "Audit trail" }).click();
  await expect(page.getByRole("heading", { name: "Audit trail" })).toBeVisible();
  await page.getByLabel("Action").selectOption("report.decided");
  await page.getByRole("button", { name: "Apply" }).click();
  const rows = page.getByRole("region", { name: "Audit events" }).getByRole("row");
  await expect(rows.nth(1)).toContainText("report.decided");
  await expectAccessible(page, "admin-audit");
});
