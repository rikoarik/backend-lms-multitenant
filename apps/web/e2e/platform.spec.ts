import { expect, test, type Page } from "@playwright/test";

const SHOTS = "../../docs/frontend/evidence/FE03/screenshots";

async function asPlatformAdmin(page: Page) {
  await page.goto("/platform/overview");
  await page.getByLabel("Simulated user identity").selectOption({ label: "Yusuf Maulana" });
  await expect(page).toHaveURL(/\/platform\/overview/);
  await expect(page.getByRole("heading", { level: 1, name: "Overview" })).toBeVisible();
}

async function goPlatform(page: Page, label: string) {
  const menu = page.getByRole("button", { name: "Open navigation" });
  if (await menu.isVisible().catch(() => false)) await menu.click();
  await page.getByRole("link", { name: label, exact: true }).click();
  await page.keyboard.press("Escape");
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

test("PL-01 overview shows defined metrics, alerts and real service health", async ({ page }, testInfo) => {
  await asPlatformAdmin(page);
  await expect(page.getByText("Active tenants")).toBeVisible();
  await expect(page.getByText("Trials expiring in 14 days")).toBeVisible();
  await expect(page.getByText("Invoices due or pending")).toBeVisible();
  await expect(page.getByText("Services degraded")).toBeVisible();
  await expect(page.getByRole("heading", { name: "Service health" })).toBeVisible();
  await expect(page.getByText("Aurora Skills Academy media processing only")).toBeVisible();
  await expect(page.getByText("Rimba Labs is past due")).toBeVisible();
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/pl-01-overview-${testInfo.project.name}.png`, fullPage: true });
});

test("PL-02 lifecycle suspend needs reason, slug confirmation and re-auth copy", async ({ page }, testInfo) => {
  await asPlatformAdmin(page);
  await goPlatform(page, "Tenants");
  await expect(page.getByRole("heading", { level: 1, name: "Tenants" })).toBeVisible();
  await page.getByRole("link", { name: "Open t_rimba" }).click();
  await expect(page.getByRole("heading", { name: "Rimba Labs" })).toBeVisible();

  await page.getByRole("button", { name: "Suspend tenant" }).click();
  const dialog = page.getByRole("dialog");
  await expect(dialog.getByText("Suspend Rimba Labs?", { exact: true })).toBeVisible();
  await expect(dialog.getByText("Media and learning records are retained; suspension never deletes tenant data.")).toBeVisible();
  await dialog.getByLabel("Reason").fill("short");
  await dialog.getByLabel("Type the tenant slug to confirm").fill("rimba");
  await dialog.getByRole("button", { name: /Suspend \(requires re-auth\)/ }).click();
  await expect(page.getByText(/at least 8 characters/)).toBeVisible();

  await dialog.getByLabel("Reason").fill("Invoice unresolved after the grace period");
  await dialog.getByRole("button", { name: /Suspend \(requires re-auth\)/ }).click();
  await expect(page.getByText(/Suspension of Rimba Labs requires re-authentication/)).toBeVisible();
  await expect(page.getByText(/Nothing was suspended/)).toBeVisible();

  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/pl-02-tenants-${testInfo.project.name}.png`, fullPage: true });
});

test("PL-02/PL-07 support access rejects missing reason and self-approval, then ends a grant", async ({ page }, testInfo) => {
  await asPlatformAdmin(page);
  await goPlatform(page, "Support");
  await expect(page.getByRole("heading", { level: 1, name: "Support & restricted access" })).toBeVisible();

  await page.locator("#support-case").click();
  await page.getByRole("option", { name: /SUP-1043/ }).click();
  await page.locator("#support-reason").fill("");
  await page.getByRole("button", { name: "Request access" }).click();
  await expect(page.getByText("A reason is required for scoped support access.")).toBeVisible();

  await page.locator("#support-reason").fill("Assisted reconciliation review");
  await page.getByRole("button", { name: "Request access" }).click();
  await expect(page.getByRole("list", { name: "Support grants" }).getByText(/SUP-1043 · Rimba Labs/).first()).toBeVisible();

  await page.getByRole("button", { name: "Approve requested access" }).click();
  await expect(page.getByText(/second platform administrator must approve/)).toBeVisible();

  await page.locator("#support-case").click();
  await page.getByRole("option", { name: /SUP-1042/ }).click();
  await page.getByRole("button", { name: "End active access" }).click();
  await expect(page.getByText(/Support access active · SUP-1042/)).toHaveCount(0);

  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/pl-07-support-${testInfo.project.name}.png`, fullPage: true });
});

test("PL-05 reconciliation separates ledgers, shows pending and has no card data", async ({ page }, testInfo) => {
  await asPlatformAdmin(page);
  await goPlatform(page, "Billing");
  await expect(page.getByRole("heading", { level: 1, name: "Subscription reconciliation" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Two separate ledgers" })).toBeVisible();
  await expect(page.getByText(/No card number/)).toBeVisible();
  await expect(page.getByText("INV-PL-2026-0043").first()).toBeVisible();
  await expect(page.getByText("Pending verification").first()).toBeVisible();
  await expect(page.getByRole("button", { name: "Export reconciliation" })).toHaveCount(1);

  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/pl-05-billing-${testInfo.project.name}.png`, fullPage: true });
});
