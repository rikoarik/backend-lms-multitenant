import { defineConfig, devices } from "@playwright/test";

const baseURL = process.env.PW_BASE_URL ?? "http://localhost:3100";
const useExternalServer = process.env.PW_NO_SERVER === "1";

export default defineConfig({
  testDir: "./e2e",
  fullyParallel: false,
  workers: 1,
  retries: 0,
  reporter: [["list"], ["html", { open: "never" }]],
  use: {
    baseURL,
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
  },
  projects: [
    { name: "desktop", use: { ...devices["Desktop Chrome"], viewport: { width: 1440, height: 900 } } },
    {
      name: "wide",
      use: { browserName: "chromium", viewport: { width: 1280, height: 900 } },
    },
    {
      name: "tablet",
      use: { browserName: "chromium", viewport: { width: 1024, height: 768 } },
    },
    {
      name: "tabletPortrait",
      use: { browserName: "chromium", viewport: { width: 768, height: 1024 }, hasTouch: true },
    },
    {
      name: "small",
      use: { browserName: "chromium", viewport: { width: 360, height: 800 }, isMobile: true, hasTouch: true, deviceScaleFactor: 2 },
    },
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
  webServer: useExternalServer
    ? undefined
    : {
        command: "npx next dev -p 3100",
        url: baseURL,
        reuseExistingServer: true,
        timeout: 120_000,
        env: { LMS_DEMO: "1", NEXT_PUBLIC_LMS_DEMO: "1" },
      },
});
