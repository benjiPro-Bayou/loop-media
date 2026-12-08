import { defineConfig } from "@playwright/test";

// End-to-end tests against the running development stack. Serves the
// production build (npm run build) with vite preview unless LOOP_PORTAL_URL
// points at a running portal.
export default defineConfig({
  testDir: "e2e",
  timeout: 90_000,
  retries: 0,
  workers: 1, // tests reset the same OTP enrolments
  use: {
    baseURL: process.env.LOOP_PORTAL_URL ?? "http://localhost:3001",
    viewport: { width: 1440, height: 900 },
    trace: "off",
    screenshot: "only-on-failure",
    launchOptions: process.env.LOOP_CHROMIUM_PATH ? { executablePath: process.env.LOOP_CHROMIUM_PATH } : {},
  },
  webServer: process.env.LOOP_PORTAL_URL ? undefined : { command: "npx vite preview --port 3001 --strictPort", url: "http://localhost:3001", reuseExistingServer: true },
  reporter: [["list"]],
});
