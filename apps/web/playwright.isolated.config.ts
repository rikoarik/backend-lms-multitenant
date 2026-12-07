import { defineConfig, devices } from "@playwright/test";

/**
 * Verification config for an already-built demo server.
 * Use when the dev server is not desired (e.g. parallel agents editing the tree):
 *   npm run build:demo
 *   LMS_DEMO=1 npx next start -p 3120
 *   PW_BASE_URL=http://localhost:3120 npx playwright test -c playwright.isolated.config.ts
 */
export default defineConfig({
  testDir: "./e2e",
  fullyParallel: false,
  workers: 1,
  retries: 0,
  reporter: [["list"], ["html", { open: "never" }]],
  use: {
    baseURL: process.env.PW_BASE_URL ?? "http://localhost:3120",
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
  },
  projects: [
    { name: "desktop", use: { ...devices["Desktop Chrome"], viewport: { width: 1440, height: 900 } } },
    { name: "wide", use: { browserName: "chromium", viewport: { width: 1280, height: 900 } } },
    { name: "tablet", use: { browserName: "chromium", viewport: { width: 1024, height: 768 } } },
    { name: "tabletPortrait", use: { browserName: "chromium", viewport: { width: 768, height: 1024 }, hasTouch: true } },
    { name: "small", use: { browserName: "chromium", viewport: { width: 360, height: 800 }, isMobile: true, hasTouch: true, deviceScaleFactor: 2 } },
    {
      name: "mobile",
      use: {
        browserName: "chromium",
        viewport: { width: 390, height: 844 },
        isMobile: true,
        hasTouch: true,
        deviceScaleFactor: 2,
      },
    },
  ],
});
