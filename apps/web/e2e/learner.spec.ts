import { expect, test, type Page } from "@playwright/test";

const SHOTS = "../../docs/frontend/evidence/FE05/screenshots";

async function asLearner(page: Page) {
  await page.goto("/t/nusantara/learn");
  const identity = page.getByLabel("Simulated user identity");
  if (await identity.isVisible().catch(() => false)) {
    await identity.selectOption({ label: "Dimas Aryo" });
    await page.waitForTimeout(500);
    await page.goto("/t/nusantara/learn");
  }
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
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

test("LE-01 learner home shows resume, tasks and activity", async ({ page }, testInfo) => {
  await asLearner(page);
  await expect(page.getByRole("heading", { name: "Continue learning" })).toBeVisible();
  await expect(page.getByText("Algebra foundations").first()).toBeVisible();
  await expect(page.getByRole("heading", { name: "Tasks" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "This week" })).toBeVisible();
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/le-01-home-${testInfo.project.name}.png`, fullPage: true });
});

test("LE-04 player shows offline pending completion and an AI shell that never sends", async ({ page }, testInfo) => {
  await asLearner(page);
  await page.goto("/t/nusantara/learn/offerings/offering_first/lessons/les_alg_1");
  await expect(page.getByRole("heading", { level: 1, name: "Linear equations" })).toBeVisible();
  await page.getByLabel("Simulate offline").check();
  await expect(page.getByText(/stays pending until the server confirms/i)).toBeVisible();
  await expect(page.getByRole("heading", { name: "AI study helper (shell)" })).toBeVisible();
  await expect(page.getByText(/does not call an AI provider/i)).toBeVisible();
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/le-04-player-${testInfo.project.name}.png`, fullPage: true });
});

test("LE-06 attempt keeps the timer server-authoritative and submits to review", async ({ page }, testInfo) => {
  await asLearner(page);
  await page.goto("/t/nusantara/learn/assessments/as_algebra_check/attempt");
  await expect(page.getByRole("heading", { level: 1, name: "Algebra check-in" })).toBeVisible();
  await expect(page.getByText(/refreshing this page does not reset the timer/i)).toBeVisible();
  await page.getByLabel("Option A").first().check();
  await page.getByRole("button", { name: "Submit attempt" }).click();
  await expect(page.getByText(/submitted to the server/i)).toBeVisible();
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/le-06-attempt-${testInfo.project.name}.png`, fullPage: true });
});

test("LE-07 withheld result never shows a zero score", async ({ page }, testInfo) => {
  await asLearner(page);
  await page.goto("/t/nusantara/learn/assessments/as_algebra_check/results");
  await expect(page.getByRole("heading", { level: 1, name: "Algebra check-in result" })).toBeVisible();
  await expect(page.getByText(/not shown until the release policy allows it/i).first()).toBeVisible();
  await expect(page.getByText("0 / 100")).toHaveCount(0);
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/le-07-result-${testInfo.project.name}.png`, fullPage: true });
});

test("LE-12 public verification exposes minimum data for a valid and unknown token", async ({ page }, testInfo) => {
  await page.goto("/verify/VERIFY-ALG-0142");
  await expect(page.getByRole("heading", { level: 1, name: "Certificate verification" })).toBeVisible();
  await expect(page.getByText("Valid certificate")).toBeVisible();
  await expect(page.locator("#main-content").getByText("Dimas Aryo").first()).toBeVisible();
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/le-12-verify-${testInfo.project.name}.png`, fullPage: true });

  await page.goto("/verify/UNKNOWN");
  await expect(page.locator("#main-content").getByText("Not found").first()).toBeVisible();
  await expect(page.locator("#main-content").getByText("Not disclosed").first()).toBeVisible();
});
