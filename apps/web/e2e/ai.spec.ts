import { expect, test, type Page } from "@playwright/test";

const SHOTS = "../../docs/frontend/evidence/FE07/screenshots";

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

async function asInstructor(page: Page) {
  await page.goto("/t/nusantara/learning/courses");
  const identity = page.getByLabel("Simulated user identity");
  if (await identity.isVisible().catch(() => false)) {
    await identity.selectOption({ label: "Sari Wulandari" });
    await page.waitForTimeout(500);
    await page.goto("/t/nusantara/ai/authoring");
  }
  await expect(page.getByRole("heading", { level: 1, name: "Draft assistant" })).toBeVisible();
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

test("AI-01 tutor is consent-gated and never calls a model", async ({ page }, testInfo) => {
  await asLearner(page);
  await page.goto("/t/nusantara/learn/ai");
  await expect(page.getByRole("heading", { level: 1, name: "Contextual tutor" })).toBeVisible();
  await expect(page.getByText(/AI help restricted/i)).toBeVisible();
  await expect(page.getByText(/no model is connected/i)).toBeVisible();
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/ai-01-tutor-${testInfo.project.name}.png`, fullPage: true });
});

test("AI-02 authoring produces a draft that is never auto-published", async ({ page }, testInfo) => {
  await asInstructor(page);
  await expect(page.getByRole("heading", { level: 1, name: "Draft assistant" })).toBeVisible();
  await expect(page.getByText(/nothing is published automatically/i)).toBeVisible();
  await page.getByLabel("Prompt").fill("Draft a lesson on fractions");
  await page.locator("#authoring-kind").click();
  await page.getByRole("option", { name: "Lesson" }).click();
  await page.getByRole("button", { name: "Run draft job" }).click();
  await expect(page.getByText(/Synthetic lesson draft/i).first()).toBeVisible();
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/ai-02-authoring-${testInfo.project.name}.png`, fullPage: true });
});

test("AI-03 suggestion reject requires a reason", async ({ page }) => {
  await asInstructor(page);
  await page.goto("/t/nusantara/ai/review");
  await expect(page.getByRole("heading", { level: 1, name: "Suggestion queue" })).toBeVisible();
  await page.getByLabel("Reason").fill("");
  await page.getByRole("button", { name: "Reject" }).click();
  await expect(page.getByText(/Record a reason of at least 8 characters when rejecting/i)).toBeVisible();
  await assertNoPageOverflow(page);
});

test("AI-04 settings never return a credential", async ({ page }, testInfo) => {
  await page.goto("/t/nusantara/ai/settings");
  const identity = page.getByLabel("Simulated user identity");
  if (await identity.isVisible().catch(() => false)) {
    await identity.selectOption({ label: "Rani Prameswari" });
    await page.waitForTimeout(500);
    await page.goto("/t/nusantara/ai/settings");
  }
  await expect(page.getByRole("heading", { level: 1, name: "Tenant AI configuration" })).toBeVisible();
  await expect(page.getByText(/value never returned/i)).toBeVisible();
  await expect(page.getByText(/no secret is read/i)).toBeVisible();
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/ai-04-settings-${testInfo.project.name}.png`, fullPage: true });
});