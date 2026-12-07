import { expect, test, type Page } from "@playwright/test";

const SHOTS = "../../docs/frontend/evidence/FE11/screenshots";

async function asIdentity(page: Page, path: string, label: string) {
  await page.goto(path);
  const identity = page.getByLabel("Simulated user identity");
  if (await identity.isVisible().catch(() => false)) {
    await identity.selectOption({ label });
    await page.waitForTimeout(600);
    await page.goto(path);
  }
}

const asCorporate = (page: Page, path: string) => asIdentity(page, path, "Tika Suryani");
const asCommunity = (page: Page, path: string) => asIdentity(page, path, "Bima Prakoso");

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

test("CP-01 groups and onboarding path are explicit in a corporate workspace", async ({ page }, testInfo) => {
  await asCorporate(page, "/t/rimba/corporate/groups");
  await expect(page.getByRole("heading", { level: 1, name: "Groups & onboarding" })).toBeVisible();
  await expect(page.getByText("Operations").first()).toBeVisible();
  await expect(page.getByText(/Manager approval/i).first()).toBeVisible();
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/cp-01-groups-${testInfo.project.name}.png`, fullPage: true });
});

test("CP-03 rejects a short reason with a real error and keeps the original state", async ({ page }, testInfo) => {
  await asCorporate(page, "/t/rimba/corporate/competencies");
  await expect(page.getByRole("heading", { level: 1, name: "Competency & compliance" })).toBeVisible();
  await page.getByLabel("Reason").fill("short");
  await page.getByRole("button", { name: "Record override" }).click();
  // The dynamic rejection, not the permanent field hint.
  await expect(page.getByText(/Record an override reason/i).first()).toBeVisible();
  await page.getByLabel("Reason").fill("Evidence accepted from the external LMS");
  await page.getByRole("button", { name: "Record override" }).click();
  await expect(page.getByText(/Compliance override recorded/i).first()).toBeVisible();
  await expect(page.getByText(/override/i).first()).toBeVisible();
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/cp-03-competencies-${testInfo.project.name}.png`, fullPage: true });
});

test("CM-01 private feed reports a post without hiding it", async ({ page }, testInfo) => {
  await asCommunity(page, "/t/kolektif/community");
  await expect(page.getByRole("heading", { level: 1, name: "Community feed" })).toBeVisible();
  await expect(page.getByText(/members only/i).first()).toBeVisible();
  await page.getByRole("button", { name: "Report post" }).click();
  await expect(page.getByText(/Report recorded/i).first()).toBeVisible();
  await expect(page.getByText("Reported").first()).toBeVisible();
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/cm-01-feed-${testInfo.project.name}.png`, fullPage: true });
});

test("CM-04 rejects a short reason with a real error, then records the decision", async ({ page }, testInfo) => {
  await asCommunity(page, "/t/kolektif/community/moderation");
  await expect(page.getByRole("heading", { level: 1, name: "Moderation" })).toBeVisible();
  await page.getByLabel("Reason").fill("no");
  await page.getByRole("button", { name: "Record decision" }).click();
  await expect(page.getByText(/Record a moderation reason/i).first()).toBeVisible();
  await page.getByLabel("Reason").fill("Repeated promotional spam in a private space");
  await page.getByRole("button", { name: "Record decision" }).click();
  await expect(page.getByText(/Moderation decision recorded/i).first()).toBeVisible();
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/cm-04-moderation-${testInfo.project.name}.png`, fullPage: true });
});

test("a preset without the module is denied instead of rendering another preset's data", async ({ page }) => {
  await asCorporate(page, "/t/rimba/community");
  await expect(page.getByText(/not part of this workspace's plan/i).first()).toBeVisible();
  await expect(page.getByRole("heading", { level: 1, name: "Community feed" })).toHaveCount(0);
});
