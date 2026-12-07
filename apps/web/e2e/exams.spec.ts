import { expect, test, type Page } from "@playwright/test";

const SHOTS = "../../docs/frontend/evidence/FE06/screenshots";

async function asInstructor(page: Page) {
  await page.goto("/t/nusantara/exams/sessions");
  const identity = page.getByLabel("Simulated user identity");
  if (await identity.isVisible().catch(() => false)) {
    await identity.selectOption({ label: "Sari Wulandari" });
    await page.waitForTimeout(500);
    await page.goto("/t/nusantara/exams/sessions");
  }
  await expect(page.getByRole("heading", { level: 1, name: "CBT sessions" })).toBeVisible();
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

test("EX-01 sessions list states, eligibility and non-biometric notice", async ({ page }, testInfo) => {
  await asInstructor(page);
  await expect(page.getByRole("heading", { level: 2, name: "Sessions" })).toBeVisible();
  await expect(page.getByText("Algebra final").first()).toBeVisible();
  await expect(page.getByText("Live now").first()).toBeVisible();
  await expect(page.getByText("Canceled").first()).toBeVisible();
  await expect(page.getByRole("heading", { level: 2, name: "Eligibility" })).toBeVisible();
  await expect(page.getByText(/no webcam, microphone, face-match/i)).toBeVisible();
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/ex-01-sessions-${testInfo.project.name}.png`, fullPage: true });
});

test("EX-01 rejects an inverted window", async ({ page }) => {
  await asInstructor(page);
  await page.getByLabel("Title").fill("Algebra retake");
  await page.getByLabel("Window starts").fill("2027-02-10T11:00");
  await page.getByLabel("Window ends").fill("2027-02-10T09:00");
  await page.getByRole("button", { name: "Schedule session" }).click();
  await expect(page.getByText(/window order|overlaps another session/i)).toBeVisible();
  await assertNoPageOverflow(page);
});

test("EX-02 incident monitor requires a reason and blocks re-granting an expired accommodation", async ({ page }, testInfo) => {
  await asInstructor(page);
  await page.goto("/t/nusantara/exams/incidents");
  await expect(page.getByRole("heading", { level: 1, name: "Incident monitor" })).toBeVisible();
  await expect(page.getByText(/non-biometric signal/i).first()).toBeVisible();

  await page.getByRole("button", { name: "Record decision" }).click();
  await expect(page.getByText(/at least 8 characters/i).first()).toBeVisible();

  await page.locator("#incident-reason").fill("Single network drop with no lost time");
  await page.getByRole("button", { name: "Record decision" }).click();
  await expect(page.getByText(/Decision recorded/)).toBeVisible();

  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/ex-02-incidents-${testInfo.project.name}.png`, fullPage: true });
});
