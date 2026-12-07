import { expect, test, type Page } from "@playwright/test";

const SHOTS = "../../docs/frontend/evidence/FE08/screenshots";

async function asInstructor(page: Page, path = "/t/nusantara/live/sessions") {
  await page.goto(path);
  const identity = page.getByLabel("Simulated user identity");
  if (await identity.isVisible().catch(() => false)) {
    await identity.selectOption({ label: "Sari Wulandari" });
    await page.waitForTimeout(500);
    await page.goto(path);
  }
}

async function asLearner(page: Page, path: string) {
  await page.goto("/t/nusantara/learn");
  const identity = page.getByLabel("Simulated user identity");
  if (await identity.isVisible().catch(() => false)) {
    await identity.selectOption({ label: "Dimas Aryo" });
    await page.waitForTimeout(500);
  }
  await page.goto(path);
}

async function assertSingleH1(page: Page) {
  await expect(page.getByRole("heading", { level: 1 })).toHaveCount(1);
}

async function assertNoPageOverflow(page: Page) {
  const overflow = await page.evaluate(() => {
    const root = document.documentElement;
    return root.scrollWidth - root.clientWidth;
  });
  expect(overflow, "page-level horizontal overflow").toBeLessThanOrEqual(1);
}

test("LV-01 session list shows states, seats and recording policy", async ({ page }, testInfo) => {
  await asInstructor(page);
  await expect(page.getByRole("heading", { level: 1, name: "Live sessions" })).toBeVisible();
  await expect(page.getByText("Algebra review live").first()).toBeVisible();
  await expect(page.getByText("Live now").first()).toBeVisible();
  await expect(page.getByText("Canceled").first()).toBeVisible();
  await expect(page.getByText(/no media server/i).first()).toBeVisible();
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/lv-01-sessions-${testInfo.project.name}.png`, fullPage: true });
});

test("LV-02 lobby gates join behind consent and never requests a device", async ({ page }, testInfo) => {
  await asLearner(page, "/t/nusantara/live/sessions/lv_algebra_01/lobby");
  await expect(page.getByRole("heading", { level: 1, name: "Algebra review live" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Device and permission check" })).toBeVisible();
  await expect(page.getByText(/never requests a camera/i).first()).toBeVisible();
  await expect(page.getByRole("button", { name: "Join session" })).toBeDisabled();
  await page.getByLabel(/I consent to taking part/i).check();
  await expect(page.getByText(/read-only mode/i)).toBeVisible();
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/lv-02-lobby-${testInfo.project.name}.png`, fullPage: true });
});

test("LV-03 room states the token failure and never fakes media", async ({ page }, testInfo) => {
  await asLearner(page, "/t/nusantara/live/sessions/lv_science_live/room");
  await expect(page.getByRole("heading", { level: 1, name: "Science lab walkthrough" })).toBeVisible();
  await expect(page.getByText("Waiting for the host").first()).toBeVisible();
  await expect(page.getByText(/no join token was issued/i)).toBeVisible();
  await expect(page.getByText(/local only/i).first()).toBeVisible();
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/lv-03-room-${testInfo.project.name}.png`, fullPage: true });
});

test("LV-04 attendance correction requires a reason", async ({ page }) => {
  await asInstructor(page, "/t/nusantara/live/sessions/lv_leadership_ended/review");
  await expect(page.getByRole("heading", { level: 1, name: "Leadership clinic" })).toBeVisible();
  await page.getByLabel("Reason").fill("");
  await page.getByRole("button", { name: "Record correction" }).click();
  await expect(page.getByText(/at least 8 characters/i).first()).toBeVisible();
  await page.getByLabel("Reason").fill("Learner reconnected after a network drop");
  await page.getByRole("button", { name: "Record correction" }).click();
  await expect(page.getByText(/Attendance correction recorded/)).toBeVisible();
  await assertNoPageOverflow(page);
});

test("LV-05 replay shows a transcript and no stream URL", async ({ page }, testInfo) => {
  await asInstructor(page, "/t/nusantara/live/sessions/lv_leadership_ended/replay");
  await expect(page.getByRole("heading", { level: 1, name: "Leadership clinic" })).toBeVisible();
  await expect(page.getByText("Available").first()).toBeVisible();
  await expect(page.getByText(/no stream URL exists/i)).toBeVisible();
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/lv-05-replay-${testInfo.project.name}.png`, fullPage: true });
});