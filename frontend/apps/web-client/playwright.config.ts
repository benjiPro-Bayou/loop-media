import { defineConfig } from "@playwright/test";

// End-to-end tests against the running development stack
// (docker compose -f compose.dev.yml up -d --wait). Base URL is the web client.
export default defineConfig({
  testDir: "e2e",
  timeout: 60_000,
  retries: 0,
  workers: 1, // both tests sign in as the same development user
  use: {
    baseURL: process.env.LOOP_WEB_URL ?? "http://localhost:3000",
    trace: "off",
    screenshot: "only-on-failure",
    // A preinstalled Chromium can be used instead of a Playwright download.
    launchOptions: process.env.LOOP_CHROMIUM_PATH ? { executablePath: process.env.LOOP_CHROMIUM_PATH } : {},
  },
  reporter: [["list"]],
});
