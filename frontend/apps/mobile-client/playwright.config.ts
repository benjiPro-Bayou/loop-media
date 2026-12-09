import { defineConfig, devices } from "@playwright/test";

// End-to-end tests of the web build of the mobile app against the running
// development stack. Build first: npm run export:web.
export default defineConfig({
  testDir: "e2e",
  timeout: 60_000,
  retries: 0,
  workers: 1, // both tests sign in as the same development user
  use: {
    ...devices["Pixel 7"],
    baseURL: process.env.LOOP_MOBILE_URL ?? "http://localhost:8081",
    trace: "off",
    screenshot: "only-on-failure",
    launchOptions: process.env.LOOP_CHROMIUM_PATH ? { executablePath: process.env.LOOP_CHROMIUM_PATH } : {},
  },
  webServer: process.env.LOOP_MOBILE_URL ? undefined : { command: "node scripts/serve-web.mjs", url: "http://localhost:8081", reuseExistingServer: true },
  reporter: [["list"]],
});
