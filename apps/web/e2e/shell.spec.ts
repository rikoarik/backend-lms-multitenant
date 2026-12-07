import { expect, test, type Page } from "@playwright/test";

const SHOTS = "../../docs/frontend/evidence/FE13/screenshots";

async function asAdmin(page: Page, path: string) {
  await page.goto(path);
  const identity = page.getByLabel("Simulated user identity");
  if (await identity.isVisible().catch(() => false)) {
    await identity.selectOption({ label: "Rani Prameswari" });
    await page.waitForTimeout(400);
    await page.goto(path);
  }
}

test("sidebar collapses to a rail, keeps accessible names and persists", async ({ page }, testInfo) => {
  test.skip(testInfo.project.name !== "desktop", "collapse control is desktop-only");
  await asAdmin(page, "/t/nusantara/overview");
  const sidebar = page.locator("#app-sidebar");
  const expandedWidth = (await sidebar.boundingBox())?.width ?? 0;
  expect(expandedWidth).toBeGreaterThan(150);

  await page.getByRole("button", { name: "Collapse sidebar" }).click();
  await expect(page.getByRole("button", { name: "Expand sidebar" })).toBeVisible();
  // The rail animates its width; poll until the transition settles instead of sampling once.
  await expect
    .poll(async () => (await sidebar.boundingBox())?.width ?? 999, { message: "sidebar collapses to a rail width" })
    .toBeLessThan(100);
  // The rail keeps an accessible name for every destination.
  await expect(page.getByRole("navigation", { name: "Workspace" }).getByRole("link", { name: "Overview" })).toBeVisible();
  await page.screenshot({ path: `${SHOTS}/shell-collapsed-desktop.png`, fullPage: false });

  await page.reload();
  await expect(page.getByRole("button", { name: "Expand sidebar" })).toBeVisible();
  await page.getByRole("button", { name: "Expand sidebar" }).click();
  await expect(page.getByRole("button", { name: "Collapse sidebar" })).toBeVisible();
  await page.screenshot({ path: `${SHOTS}/shell-expanded-desktop.png`, fullPage: false });
});

test("custom dropdown selects a report and moves focus back to the trigger", async ({ page }, testInfo) => {
  await asAdmin(page, "/t/nusantara/reports");
  const trigger = page.locator("#report-select");
  await expect(trigger).toHaveAttribute("role", "combobox");
  await trigger.click();
  await expect(page.getByRole("listbox")).toBeVisible();
  await page.getByRole("option", { name: "Assessment scores" }).click();
  await expect(page.getByRole("heading", { name: "Assessment scores" })).toBeVisible();
  await expect(trigger).toBeFocused();
  if (testInfo.project.name === "desktop" || testInfo.project.name === "mobile") {
    await page.screenshot({ path: `${SHOTS}/dropdown-report-${testInfo.project.name}.png`, fullPage: true });
  }
});

test("lobby consent gates a real navigation into the room", async ({ page }) => {
  await page.goto("/t/nusantara/live/sessions/lv_science_live/lobby");
  const identity = page.getByLabel("Simulated user identity");
  if (await identity.isVisible().catch(() => false)) {
    await identity.selectOption({ label: "Sari Wulandari" });
    await page.waitForTimeout(400);
    await page.goto("/t/nusantara/live/sessions/lv_science_live/lobby");
  }
  const join = page.getByRole("button", { name: "Join session" });
  await expect(join).toBeDisabled();
  await page.getByLabel(/I consent to taking part/i).check();
  await expect(join).toBeEnabled();
  await join.click();
  await expect(page).toHaveURL(/\/live\/sessions\/lv_science_live\/room/);
});

test("spotlight quick search opens with shortcut or button, navigates, and restores focus on Escape", async ({ page }, testInfo) => {
  await asAdmin(page, "/t/nusantara/overview");
  const trigger = page.getByRole("button", { name: "Search menus, settings, and actions" });
  await expect(trigger).toBeVisible();

  await page.keyboard.press("Control+k");
  const dialog = page.getByRole("dialog", { name: "Quick search" });
  await expect(dialog).toBeVisible();
  const input = dialog.getByRole("combobox");
  await expect(input).toBeFocused();

  await input.fill("branding");
  const brandingOption = dialog.getByRole("option", { name: /Branding/ });
  await expect(brandingOption).toHaveAttribute("aria-selected", "true");
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(/\/t\/nusantara\/settings\/branding/);
  await expect(page.getByRole("heading", { level: 1, name: "Branding" })).toBeVisible();

  await trigger.click();
  await expect(dialog).toBeVisible();
  await input.fill("settings");
  const options = dialog.getByRole("option");
  expect(await options.count()).toBeGreaterThan(1);
  await page.keyboard.press("ArrowDown");
  await expect(options.nth(1)).toHaveAttribute("aria-selected", "true");
  if (testInfo.project.name === "desktop" || testInfo.project.name === "mobile") {
    await page.screenshot({ path: `${SHOTS}/spotlight-${testInfo.project.name}.png`, fullPage: false });
  }

  await page.keyboard.press("Escape");
  await expect(dialog).toBeHidden();
  await expect(trigger).toBeFocused();
});
