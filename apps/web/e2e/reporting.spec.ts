import { expect, test, type Locator, type Page } from "@playwright/test";

const SHOTS = "../../docs/frontend/evidence/FE12/screenshots";

async function asAdmin(page: Page, path: string) {
  await page.goto(path);
  const identity = page.getByLabel("Simulated user identity");
  if (await identity.isVisible().catch(() => false)) {
    await identity.selectOption({ label: "Rani Prameswari" });
    await page.waitForTimeout(500);
    await page.goto(path);
  }
}

function pageOption(page: Page, name: RegExp): Locator {
  // Scope to the custom dropdown listbox so the demo shell's native identity <select>
  // is never matched as an option.
  return page.getByRole("listbox").getByRole("option", { name });
}

async function openCombobox(page: Page, label: string) {
  await page.getByLabel(label, { exact: true }).click();
  await expect(page.getByRole("listbox")).toBeVisible();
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

test("RP-01 reports show explicit definitions and a null as not measured", async ({ page }, testInfo) => {
  await asAdmin(page, "/t/nusantara/reports");
  await expect(page.getByRole("heading", { level: 1, name: "Reports" })).toBeVisible();
  await expect(page.getByText("Course completion").first()).toBeVisible();
  await expect(page.getByText(/Not measured/i).first()).toBeVisible();
  await expect(page.getByText(/never zero/i).first()).toBeVisible();
  await openCombobox(page, "Saved view");
  await expect(pageOption(page, /Term overview/)).toBeVisible();
  await page.keyboard.press("End");
  await page.keyboard.press("Enter");
  await expect(page.getByText(/All permitted branches/i).first()).toBeVisible();

  // The detail card and its note follow the selected report, not always the first one.
  const trigger = page.locator("#report-select");
  await expect(trigger).toHaveAttribute("role", "combobox");
  await trigger.click();
  await expect(page.getByRole("listbox")).toBeVisible();
  // Drive the listbox by keyboard: a pointer click on a lower option can stall behind smooth scrolling.
  await page.keyboard.press("End");
  await page.keyboard.press("Enter");
  await expect(page.getByText(/requires the learning event store/i).first()).toBeVisible();
  await expect(page.getByText(/Selected: Course completion/i)).toHaveCount(0);

  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/rp-01-reports-${testInfo.project.name}.png`, fullPage: true });
});

test("RP-02 export stays queued, dedupes a repeat and offers no download", async ({ page }, testInfo) => {
  await asAdmin(page, "/t/nusantara/reports/exports");
  await expect(page.getByRole("heading", { level: 1, name: "Exports" })).toBeVisible();
  await page.getByRole("button", { name: "Queue export" }).click();
  await expect(page.getByText(/Export queued/i).first()).toBeVisible();
  await page.getByRole("button", { name: "Queue export" }).click();
  await expect(page.getByText(/already queued/i).first()).toBeVisible();
  await expect(page.getByRole("button", { name: "Download" }).first()).toBeDisabled();
  // No produced file may be reachable from the jobs card, and no job may claim an expiry.
  const jobs = page.getByRole("heading", { level: 2, name: "Export jobs" }).locator("xpath=ancestor::section[1]");
  await expect(jobs.locator("a[href]")).toHaveCount(0);
  await expect(page.getByText("Expired")).toHaveCount(0);
  await expect(page.getByText(/No file yet/i).first()).toBeVisible();
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/rp-02-exports-${testInfo.project.name}.png`, fullPage: true });
});

test("IN-01 shows credentials and webhooks without a secret or a delivery", async ({ page }, testInfo) => {
  await asAdmin(page, "/t/nusantara/integrations");
  await expect(page.getByRole("heading", { level: 1, name: "Connected services" })).toBeVisible();
  await expect(page.getByText(/never returned/i).first()).toBeVisible();
  await expect(page.getByRole("button", { name: "Verify" }).first()).toBeDisabled();
  await expect(page.getByText("Webhook endpoints").first()).toBeVisible();
  await expect(page.getByRole("button", { name: "Retry delivery" })).toBeDisabled();
  await expect(page.getByText(/never displayed/i).first()).toBeVisible();
  await expect(page.getByText("Not sent").first()).toBeVisible();
  await expect(page.getByText("Delivered")).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Retry delivery" })).toBeDisabled();
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/in-01-integrations-${testInfo.project.name}.png`, fullPage: true });
});

test("IN-02 maps, validates and queues an import without writing a row", async ({ page }, testInfo) => {
  await asAdmin(page, "/t/nusantara/integrations/imports");
  await expect(page.getByRole("heading", { level: 1, name: "Import mapping" })).toBeVisible();
  await expect(page.getByText(/nothing is written/i).first()).toBeVisible();
  await expect(page.getByText(/email/i).first()).toBeVisible();
  await expect(page.getByText(/Duplicate of row 4/i).first()).toBeVisible();
  await expect(page.getByText(/must be fixed before/i).first()).toBeVisible();
  await expect(page.getByRole("button", { name: "Retry import" })).toBeDisabled();
  await expect(page.getByText(/Nothing is uploaded/i).first()).toBeVisible();
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/in-02-imports-${testInfo.project.name}.png`, fullPage: true });
});

test("AT-01 templates preview a description without scheduling anything", async ({ page }) => {
  await asAdmin(page, "/t/nusantara/automation");
  await expect(page.getByRole("heading", { level: 1, name: "Rules" })).toBeVisible();
  await openCombobox(page, "Template");
  await expect(pageOption(page, /Deadline reminder/)).toBeVisible();
  await page.keyboard.press("End");
  await page.keyboard.press("Enter");
  await expect(page.getByText(/before an assignment or compliance item is due/i).first()).toBeVisible();
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
});

test("AT-01 enabling a rule requires a reason", async ({ page }, testInfo) => {
  await asAdmin(page, "/t/nusantara/automation");
  await expect(page.getByRole("heading", { level: 1, name: "Rules" })).toBeVisible();
  await expect(page.getByText(/No worker runs these rules/i).first()).toBeVisible();
  await page.getByLabel("Reason").fill("short");
  await page.getByRole("button", { name: "Save rule state" }).click();
  await expect(page.getByText(/At least 8 characters/i).first()).toBeVisible();
  await page.getByLabel("Reason").fill("Onboarding path is ready for new hires");
  await page.getByRole("button", { name: "Save rule state" }).click();
  await expect(page.getByText(/Rule enabled in this demo session/i).first()).toBeVisible();
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/at-01-automation-${testInfo.project.name}.png`, fullPage: true });
});

test("AT-02 run history names the failing step and disables retry", async ({ page }, testInfo) => {
  await asAdmin(page, "/t/nusantara/automation/runs");
  await expect(page.getByRole("heading", { level: 1, name: "Run history" })).toBeVisible();
  await expect(page.getByText(/Resolve supervisor/i).first()).toBeVisible();
  await expect(page.getByRole("button", { name: "Retry run" })).toBeDisabled();
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/at-02-runs-${testInfo.project.name}.png`, fullPage: true });
});
