import { expect, test } from "@playwright/test";
import { expectAccessible } from "../../web-client/e2e/a11y";
import { devPassword, newestPublished, republish, resetOtp, seedRemoval, staffSignIn } from "../../web-client/e2e/stack";

const API = process.env.LOOP_API_URL ?? "http://localhost:8080";

async function creator(): Promise<{ id: string; token: string }> {
  const r = await fetch(`${API}/auth/realms/loop/protocol/openid-connect/token`, {
    method: "POST",
    body: new URLSearchParams({ grant_type: "password", client_id: "loop-dev-cli", username: "creator", password: devPassword("creator") }),
  });
  const token = ((await r.json()) as { access_token: string }).access_token;
  const me = (await (await fetch(`${API}/v1/users/me`, { headers: { Authorization: `Bearer ${token}` } })).json()) as { id: string };
  return { ...me, token };
}

let cleanup: (() => void)[] = [];
test.afterEach(() => {
  for (const f of cleanup) f();
  cleanup = [];
});

test("a creator appeals a removal and a second moderator overturns it", async ({ page }) => {
  const c = await creator();
  const video = newestPublished(c.id);
  expect(video, "the creator needs a processed, published video (critical.spec publishes one)").not.toBeNull();
  cleanup.push(() => republish(video!));
  seedRemoval(video!, c.id);

  // The creator sees the removal and appeals it.
  const status = (await (await fetch(`${API}/v1/account/status`, { headers: { Authorization: `Bearer ${c.token}` } })).json()) as {
    removed_videos: { video_id: string }[];
  };
  expect(status.removed_videos.map((v) => v.video_id)).toContain(video);
  const statement = `e2e appeal ${Date.now()}`;
  const filed = await fetch(`${API}/v1/appeals`, {
    method: "POST",
    headers: { Authorization: `Bearer ${c.token}`, "Content-Type": "application/json", "Idempotency-Key": crypto.randomUUID() },
    body: JSON.stringify({ target_type: "video", video_id: video, statement }),
  });
  expect(filed.status).toBe(201);

  // 04 Appeals: the staff user did not take it down, so they can decide.
  resetOtp("staff");
  await page.goto("/");
  await staffSignIn(page, "staff");
  await page.getByRole("link", { name: "Appeals" }).click();
  await expect(page.getByRole("heading", { name: "Appeals" })).toBeVisible();
  await page.getByRole("button", { name: new RegExp(statement) }).click();
  await expect(page.getByText(`“${statement}”`).last()).toBeVisible();
  await page.waitForLoadState("networkidle");
  await expectAccessible(page, "admin-appeal");

  await page.getByRole("button", { name: "Overturn · restore video" }).click();
  await expect(page.getByRole("alert")).toHaveText("Add a reviewer note first.");
  await page.getByLabel(/^Reviewer note/).fill("Context shows satire, not spam");
  await page.getByRole("button", { name: "Overturn · restore video" }).click();
  await expect(page.getByText(/^Overturned ·/)).toBeVisible();
  await expect(page.getByRole("heading", { name: "Second review" })).toHaveCount(0);

  const back = await fetch(`${API}/v1/videos/${video}`, { headers: { Authorization: `Bearer ${c.token}` } });
  expect(((await back.json()) as { state: string }).state).toBe("published");
  const after = (await (await fetch(`${API}/v1/account/status`, { headers: { Authorization: `Bearer ${c.token}` } })).json()) as {
    removed_videos: unknown[];
    appeals: { statement: string; status: string; decision_note: string }[];
  };
  expect(after.appeals.find((a) => a.statement === statement)).toMatchObject({ status: "overturned", decision_note: "Context shows satire, not spam" });
});
