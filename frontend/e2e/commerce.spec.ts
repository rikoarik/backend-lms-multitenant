import { expect, test, type Page } from "@playwright/test";

const SHOTS = process.env.PW_COMMERCE_SCREENSHOTS ?? "../docs/frontend/evidence/FE09/screenshots";

async function asBuyer(page: Page, path: string) {
  await page.goto("/t/nusantara/learn");
  const identity = page.getByLabel("Simulated user identity");
  if (await identity.isVisible().catch(() => false)) {
    await identity.selectOption({ label: "Dimas Aryo" });
    await page.waitForTimeout(500);
  }
  await page.goto(path);
}

async function asAdmin(page: Page, path: string) {
  await page.goto("/t/nusantara/commerce/listings");
  const identity = page.getByLabel("Simulated user identity");
  if (await identity.isVisible().catch(() => false)) {
    await identity.selectOption({ label: "Rani Prameswari" });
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

test("CO-01 storefront separates price from visibility", async ({ page }, testInfo) => {
  await asBuyer(page, "/t/nusantara/commerce");
  await expect(page.getByRole("heading", { level: 1, name: "Storefront" })).toBeVisible();
  await expect(page.getByText("Data literacy basics").first()).toBeVisible();
  await expect(page.getByText(/Restricted · invitation/i).first()).toBeVisible();
  await expect(page.getByText(/no payment provider is connected/i).first()).toBeVisible();
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/co-01-storefront-${testInfo.project.name}.png`, fullPage: true });
});

test("CO-02 checkout never confirms a payment", async ({ page }, testInfo) => {
  await asBuyer(page, "/t/nusantara/commerce/checkout");
  await expect(page.getByRole("heading", { level: 1, name: "Cart and quote" })).toBeVisible();
  await expect(page.getByText(/Checkout ends pending/i).first()).toBeVisible();
  await expect(page.getByText(/No card number, CVV/i)).toBeVisible();
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/co-02-checkout-${testInfo.project.name}.png`, fullPage: true });
});

test("CO-05 refund requires a reason and keeps ledgers separate", async ({ page }, testInfo) => {
  await asAdmin(page, "/t/nusantara/commerce/orders");
  await expect(page.getByRole("heading", { level: 1, name: "Orders & reconciliation" })).toBeVisible();
  await expect(page.getByText(/Commerce and SaaS ledgers are separate/i)).toBeVisible();
  await expect(page.getByText("Commerce ledger").first()).toBeVisible();
  await expect(page.getByText("SaaS subscription ledger").first()).toBeVisible();

  await page.locator("#refund-reason").fill("");
  await page.getByRole("button", { name: "Record refund" }).click();
  await expect(page.getByText(/at least 8 characters/i).first()).toBeVisible();

  await page.locator("#refund-reason").fill("Cohort rescheduled by the provider");
  await page.getByRole("button", { name: "Record refund" }).click();
  await expect(page.getByText(/Refund recorded as a ledger entry/)).toBeVisible();
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/co-05-orders-${testInfo.project.name}.png`, fullPage: true });
});

test("CO-06 export stays queued without a worker", async ({ page }, testInfo) => {
  await asAdmin(page, "/t/nusantara/commerce/reports");
  await expect(page.getByRole("heading", { level: 1, name: "Sales" })).toBeVisible();
  await expect(page.getByText(/No worker is connected/i)).toBeVisible();
  await page.getByRole("button", { name: "Queue CSV export" }).click();
  await expect(page.getByText(/no file was produced/i)).toBeVisible();
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/co-06-reports-${testInfo.project.name}.png`, fullPage: true });
});
