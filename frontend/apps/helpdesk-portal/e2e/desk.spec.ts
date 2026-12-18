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

/** The creator's access token (development password grant, as the smoke test uses). */
async function creator(): Promise<Record<string, string>> {
  const r = await fetch(`${API}/auth/realms/loop/protocol/openid-connect/token`, {
    method: "POST",
    body: new URLSearchParams({ grant_type: "password", client_id: "loop-dev-cli", username: "creator", password: devPassword("creator") }),
  });
  if (!r.ok) throw new Error(`creator sign-in: ${r.status}`);
  const token = ((await r.json()) as { access_token: string }).access_token;
  return { Authorization: `Bearer ${token}`, "Content-Type": "application/json" };
}

test("an agent answers and solves a customer's ticket, and the customer sees the reply", async ({ page }) => {
  const h = await creator();
  const subject = `Payout question ${Date.now()}`;
  const r = await fetch(`${API}/v1/support/tickets`, {
    method: "POST",
    headers: { ...h, "Idempotency-Key": crypto.randomUUID() },
    body: JSON.stringify({ subject, category: "payments", channel: "app", body: "My payout still shows pending." }),
  });
  expect(r.status).toBe(201);
  const { id, number } = (await r.json()) as { id: string; number: number };

  resetOtp("staff");
  await page.goto("/");
  await staffSignIn(page, "staff");
  await expect(page.getByRole("heading", { name: "Support desk" })).toBeVisible();
  await page.getByRole("tab", { name: /Unassigned/ }).click();
  await page.waitForLoadState("networkidle");
  await expectAccessible(page, "helpdesk-queue");

  await go(page, `/tickets/${id}`);
  const ticket = page.getByRole("region", { name: `Ticket SUP-${number}` });
  await expect(ticket.getByRole("heading", { name: subject })).toBeVisible();
  await expect(ticket.getByText("My payout still shows pending.")).toBeVisible();
  await page.waitForLoadState("networkidle");
  await expectAccessible(page, "helpdesk-ticket");

  // The customer's coins, opened on purpose (audited).
  const coins = page.getByRole("region", { name: "Coins" });
  await coins.getByRole("button", { name: "Show coins" }).click();
  await expect(coins.getByText("Balance")).toBeVisible();
  await expect(coins.getByText("Wallet history")).toBeVisible();

  // Take it, leave a note, then answer with a macro and solve.
  await ticket.getByRole("button", { name: "Assign to me" }).click();
  await expect(ticket.getByRole("button", { name: "Release" })).toBeVisible();
  await ticket.getByLabel("Internal note").check();
  await ticket.getByLabel("Note for agents").fill("Checked: payout is with finance.");
  await ticket.getByRole("button", { name: "Add note" }).click();
  await expect(ticket.getByRole("list", { name: "Conversation" }).getByText("Checked: payout is with finance.")).toBeVisible();
  await ticket.getByRole("button", { name: "Payout timing" }).click();
  await ticket.getByRole("button", { name: "Send & solve" }).click();
  await expect(ticket.getByText("Solved", { exact: true })).toBeVisible();

  // The customer sees the answer but not the note.
  const mine = (await (await fetch(`${API}/v1/support/tickets/${id}`, { headers: h })).json()) as {
    status: string;
    messages: { from_agent: boolean; body: string }[];
  };
  expect(mine.status).toBe("solved");
  expect(mine.messages.map((m) => m.from_agent)).toEqual([false, true]);
  expect(mine.messages[1]!.body).toContain("finance team");
});

test("users without the support role are turned away", async ({ page }) => {
  resetOtp("finance");
  await page.goto("/");
  await staffSignIn(page, "finance");
  await expect(page.getByText("This portal needs the support role.")).toBeVisible();
});
