import { defineConfig, devices } from "@playwright/test";

// macOS hosts can reject Chromium's Mach-port rendezvous (SIGTRAP) unless the
// browser runs single-process. CI leaves this unset and keeps Playwright's
// defaults; local runs pass e.g.
// PW_CHROMIUM_ARGS="--disable-features=MachPortRendezvousKit,MacAllowBackgroundingProcesses --single-process".
const chromiumArgs = (process.env.PW_CHROMIUM_ARGS ?? "").split(/\s+/).filter(Boolean);

export default defineConfig({
  testDir: "./e2e-live",
  timeout: 90_000,
  expect: { timeout: 20_000 },
  use: {
    ...devices["Desktop Chrome"],
    baseURL: process.env.PW_BASE_URL ?? "http://127.0.0.1:3100",
    launchOptions: {
      ...(process.env.PW_CHROMIUM_EXECUTABLE_PATH ? { executablePath: process.env.PW_CHROMIUM_EXECUTABLE_PATH } : {}),
      ...(chromiumArgs.length ? { args: chromiumArgs } : {}),
    },
  },
});
