import { expect, test, type Page } from "@playwright/test";

const SHOTS = "../../docs/frontend/evidence/FE02/screenshots";

async function assertNoPageOverflow(page: Page) {
  const overflow = await page.evaluate(() => {
    const root = document.documentElement;
    return root.scrollWidth - root.clientWidth;
  });
  expect(overflow, "page-level horizontal overflow").toBeLessThanOrEqual(1);
}

test("TN-01 tenant overview shows scoped KPIs, chart, queues and checklist", async ({ page }, testInfo) => {
  await page.goto("/t/nusantara/overview");
  await expect(page.getByRole("heading", { name: "Nusantara Institute overview" })).toBeVisible();
  await expect(page.getByText("Active learners")).toBeVisible();
  await expect(page.getByText("Completion rate")).toBeVisible();
  await expect(page.getByRole("heading", { name: "Learning activity" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Awaiting grading" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Setup checklist" })).toBeVisible();
  await expect(page.getByRole("row").filter({ hasText: "Jakarta Campus" }).first()).toBeVisible();

  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/tn-01-overview-${testInfo.project.name}.png`, fullPage: true });

  if (testInfo.project.name === "mobile") {
    await page.getByRole("button", { name: "Open navigation" }).click();
    await expect(page.getByRole("complementary", { name: "Primary" })).toBeVisible();
  }
});

test("TN-03 members search, invite dialog and scoped notice", async ({ page }, testInfo) => {
  await page.goto("/t/nusantara/organization/members");
  await expect(page.getByRole("heading", { name: "Members" })).toBeVisible();
  await expect(page.getByText("Scoped administration")).toBeVisible();
  const roster = page.locator("#main-content");
  const visibleMember = (name: string) => roster.getByText(name, { exact: true }).filter({ visible: true });
  await expect(visibleMember("Rani Prameswari")).toBeVisible();

  const search = page.getByLabel("Search members by name or email");
  await search.fill("Citra");
  await expect(visibleMember("Citra Dewi")).toBeVisible();
  await expect(visibleMember("Rani Prameswari")).toHaveCount(0);
  await expect(page.getByText("Showing 1 of 11 members in this scope")).toBeVisible();

  await search.fill("");
  const directoryRegion = page.getByRole("region", { name: "Member directory, scrollable" });
  if (await directoryRegion.isVisible().catch(() => false)) {
    await expect(directoryRegion).toBeVisible();
  } else {
    // <=767px: the member table is intentionally replaced by cards; the cards list
    // carries the same people and the same detail entry points.
    await expect(page.getByRole("list", { name: "Member list" }).first()).toBeVisible();
  }
  const detailOpener = page
    .locator('#main-content button[aria-label="View details for Citra Dewi"]:visible')
    .first();
  await detailOpener.click();
  const detail = page.getByRole("dialog");
  await expect(detail.getByText("citra@student.example")).toBeVisible();
  await expect(detail.getByText(/Branches: Jakarta Campus/)).toBeVisible();
  await expect(detail.getByRole("button", { name: "Suspend" })).toBeVisible();
  await expect(detail.getByRole("button", { name: "Close", exact: true }).first()).toBeVisible();
  await detail.getByRole("button", { name: "Close", exact: true }).last().click();

  await page.getByRole("button", { name: "Invite member" }).click();
  const dialog = page.getByRole("dialog");
  await expect(dialog.getByRole("heading", { name: "Invite a member" })).toBeVisible();
  await expect(page.getByLabel("Email address")).toBeVisible();

  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/tn-03-members-${testInfo.project.name}.png`, fullPage: true });

  await page.getByLabel("Email address").fill("new.person@student.example");
  await dialog.getByRole("button", { name: "Send invitation" }).click();
  await expect(page.getByText(/Invitation previewed for new.person@student.example/)).toBeVisible();
});

test("TN-05 branding validates accent, guards unsaved changes and saves in demo", async ({ page }, testInfo) => {
  await page.goto("/t/nusantara/settings/branding");
  await expect(page.getByRole("heading", { name: "Branding & terminology" })).toBeVisible();

  const accent = page.getByLabel("Accent hex value");
  await accent.fill("nope");
  await expect(page.getByText("Contrast check failed")).toBeVisible();
  await expect(page.getByText("Unsaved changes", { exact: true })).toBeVisible();

  await accent.fill("#0F6B5C");
  await expect(page.getByText("Contrast passes")).toBeVisible();
  await expect(page.getByText("Preview", { exact: true })).toBeVisible();

  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/tn-05-branding-${testInfo.project.name}.png`, fullPage: true });

  await page.getByRole("button", { name: "Save branding" }).click();
  await expect(page.getByText(/Branding saved to this demo session only/)).toBeVisible();
  await expect(page.getByText("Unsaved changes", { exact: true })).toHaveCount(0);

  await accent.fill("#0F6B5C");
  const reset = page.getByRole("button", { name: "Use platform default" });
  await expect(reset).toBeEnabled();
  await reset.click();
  await expect(page.getByText("Platform default", { exact: true })).toBeVisible();
  await expect(reset).toBeDisabled();
});

test("TN-11 white-label derives the config badge from the review lock", async ({ page }) => {
  await page.goto("/t/nusantara/settings/white-label");
  await expect(page.getByRole("heading", { name: "White-label app package" })).toBeVisible();
  await expect(page.getByText(/Locked · Submitted/).first()).toBeVisible();
  await expect(page.getByText("Configuration is locked while a submitted build is in review.").nth(1)).toBeVisible();
  await expect(page.getByRole("region", { name: "Build and release queue, scrollable" })).toBeVisible();
});

test("TN-04 roles expose a keyboard-focusable permission matrix", async ({ page }) => {
  await page.goto("/t/nusantara/organization/roles");
  await expect(page.getByRole("heading", { name: "Roles & permissions" })).toBeVisible();
  const matrix = page.getByRole("region", { name: "Permission matrix, scrollable" });
  await expect(matrix).toBeVisible();
  await expect(matrix).toHaveAttribute("tabindex", "0");
  await matrix.focus();
  await expect(matrix).toBeFocused();
});

test("TN-07 billing separates SaaS from commerce and blocks plan commitment", async ({ page }, testInfo) => {
  await page.goto("/t/nusantara/billing");
  await expect(page.getByRole("heading", { name: "Subscription & SaaS invoices" })).toBeVisible();
  await expect(page.getByText(/Invoice INV-2026-0114 is past due/)).toBeVisible();
  await expect(page.getByRole("heading", { name: "Course commerce" })).toBeVisible();
  await expect(page.getByText("Not enabled", { exact: true })).toBeVisible();
  await expect(page.getByText("INV-2026-0101")).toBeVisible();

  await page.getByRole("button", { name: "Preview change" }).first().click();
  const dialog = page.getByRole("dialog");
  await expect(dialog.getByRole("heading", { name: /Preview: / })).toBeVisible();
  await expect(dialog.getByText("Effective date", { exact: true })).toBeVisible();
  await expect(dialog.getByText("Tax", { exact: true })).toBeVisible();

  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/tn-07-billing-${testInfo.project.name}.png`, fullPage: true });

  await dialog.getByRole("button", { name: "Request plan change" }).click();
  await expect(page.getByText(/Plan changes need a quote or verified payment/)).toBeVisible();
});
