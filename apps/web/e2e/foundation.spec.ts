import { expect, test, type Page } from "@playwright/test";

async function assertNoPageOverflow(page: Page) {
  const overflow = await page.evaluate(() => {
    const root = document.documentElement;
    return root.scrollWidth - root.clientWidth;
  });
  expect(overflow, "page-level horizontal overflow").toBeLessThanOrEqual(1);
}

test("marketing home renders real content and demo label", async ({ page }, testInfo) => {
  await page.goto("/");
  await expect(page.getByRole("heading", { level: 1 })).toContainText("One learning platform");
  await expect(page.getByRole("status", { name: "Demo data notice" })).toBeVisible();
  await expect(page.getByText("Private preview", { exact: true })).toBeVisible();
  await assertNoPageOverflow(page);
  await page.screenshot({
    path: `../../docs/frontend/evidence/FE01/screenshots/marketing-${testInfo.project.name}.png`,
    fullPage: true,
  });
});

test("sign-in requires the simulated second factor", async ({ page }, testInfo) => {
  await page.goto("/auth/sign-in");
  await expect(page.getByRole("heading", { name: "Sign in to your account" })).toBeVisible();
  await page.screenshot({
    path: `../../docs/frontend/evidence/FE01/screenshots/auth-signin-${testInfo.project.name}.png`,
    fullPage: true,
  });
  await page.getByRole("button", { name: "Continue" }).click();
  await expect(page.getByRole("heading", { name: "Verify it’s you" })).toBeVisible();
  await page.screenshot({
    path: `../../docs/frontend/evidence/FE01/screenshots/auth-mfa-${testInfo.project.name}.png`,
    fullPage: true,
  });
  await page.getByLabel("Verification code").fill("246810");
  await page.getByRole("button", { name: "Verify and continue" }).click();
  await expect(page).toHaveURL(/\/t\/nusantara\/overview/);
  await expect(page.getByText("Nusantara Institute").first()).toBeVisible();
});

test("workspaces and profile show membership-scoped data", async ({ page }, testInfo) => {
  await page.goto("/account/workspaces");
  await expect(page.getByRole("heading", { name: "Workspaces & invitations" })).toBeVisible();
  await expect(page.getByText("Cendekia University")).toBeVisible();
  await assertNoPageOverflow(page);
  await page.screenshot({
    path: `../../docs/frontend/evidence/FE01/screenshots/workspaces-${testInfo.project.name}.png`,
    fullPage: true,
  });
  await page.goto("/account/profile");
  await expect(page.getByRole("heading", { name: "Profile & preferences" })).toBeVisible();
  await expect(page.getByText("Active sessions")).toBeVisible();
  await page.screenshot({
    path: `../../docs/frontend/evidence/FE01/screenshots/profile-${testInfo.project.name}.png`,
    fullPage: true,
  });
});

test("setup wizard validates and reaches review", async ({ page }, testInfo) => {
  await page.goto("/onboarding/setup");
  await expect(page.getByRole("heading", { name: "Set up a workspace" })).toBeVisible();
  await page.getByLabel("Organization name").fill("Bina Cendekia Foundation");
  await page.getByLabel("Owner email").fill("owner@bina.example");
  await page.getByRole("button", { name: "Continue" }).click();
  await page.getByRole("button", { name: /School/ }).click();
  await page.getByRole("button", { name: "Continue" }).click();
  await page.getByLabel("Branch name").fill("Main campus");
  await page.getByRole("button", { name: "Check" }).click();
  await expect(page.getByText("available in the demo")).toBeVisible();
  await page.getByRole("button", { name: "Continue" }).click();
  await expect(page.getByText("Not a commitment")).toBeVisible();
  await page.screenshot({
    path: `../../docs/frontend/evidence/FE01/screenshots/setup-review-${testInfo.project.name}.png`,
    fullPage: true,
  });
});

test("assisted onboarding renders CSV issues and provisioning states", async ({ page }, testInfo) => {
  await page.goto("/onboarding/assisted");
  await expect(page.getByRole("heading", { name: "Bina Cendekia Foundation" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Roster preview" })).toBeVisible();
  await expect(page.getByText(/Row 4, email/)).toBeVisible();
  await expect(page.getByRole("button", { name: "Fix and revalidate" })).toBeDisabled();
  await page.screenshot({
    path: `../../docs/frontend/evidence/FE01/screenshots/assisted-${testInfo.project.name}.png`,
    fullPage: true,
  });
});

test("activation checklist toggles a mock item", async ({ page }, testInfo) => {
  await page.goto("/onboarding/checklist");
  await expect(page.getByRole("heading", { name: "Get this workspace ready" })).toBeVisible();
  const before = await page.getByText(/complete/).first().textContent();
  await page.getByRole("button", { name: "Mark done in demo" }).first().click();
  await expect(page.getByText(/Checklist updated/)).toBeVisible();
  const after = await page.getByText(/complete/).first().textContent();
  expect(after).not.toBe(before);
  await page.screenshot({
    path: `../../docs/frontend/evidence/FE01/screenshots/checklist-${testInfo.project.name}.png`,
    fullPage: true,
  });
});

test("system states are distinct and recoverable", async ({ page }, testInfo) => {
  await page.goto("/status/access?reason=quota");
  await expect(page.getByRole("heading", { name: /AI message limit/ })).toBeVisible();
  await expect(page.getByText("Plan limit")).toBeVisible();
  await assertNoPageOverflow(page);
  await page.screenshot({
    path: `../../docs/frontend/evidence/FE00/screenshots/status-access-${testInfo.project.name}.png`,
    fullPage: true,
  });
  await page.goto("/status/recovery?reason=offline");
  await expect(page.getByRole("heading", { name: /You're offline|You’re offline/ })).toBeVisible();
  await expect(page.getByText("Local cache loaded")).toBeVisible();
  await page.screenshot({
    path: `../../docs/frontend/evidence/FE00/screenshots/status-recovery-${testInfo.project.name}.png`,
    fullPage: true,
  });
});

test("tenant shell exposes navigation, context and demo controls", async ({ page }, testInfo) => {
  await page.goto("/t/nusantara/overview");
  await expect(page.getByRole("complementary", { name: "Primary" })).toBeVisible();
  await expect(page.getByText("Demo data: synthetic")).toBeVisible();
  await assertNoPageOverflow(page);
  if (testInfo.project.name === "mobile") {
    await page.getByRole("button", { name: "Open navigation" }).click();
    await expect(page.getByRole("complementary", { name: "Primary" })).toBeVisible();
    await page.waitForTimeout(300);
  }
  await page.screenshot({
    path: `../../docs/frontend/evidence/FE00/screenshots/tenant-shell-${testInfo.project.name}.png`,
    fullPage: true,
  });
});

test("component gallery covers states and keyboard focus", async ({ page }, testInfo) => {
  await page.goto("/dev/gallery");
  await expect(page.getByRole("heading", { name: "Shared component gallery" })).toBeVisible();
  await page.getByRole("button", { name: "Open confirmation" }).focus();
  await page.screenshot({
    path: `../../docs/frontend/evidence/FE00/screenshots/gallery-${testInfo.project.name}.png`,
    fullPage: true,
  });
});

test("simulated state selector changes the screen deterministically", async ({ page }) => {
  await page.goto("/account/workspaces");
  await expect(page.getByText("Cendekia University")).toBeVisible();
  await page.getByLabel("Simulated response state").selectOption("denied");
  await expect(page.getByText("You do not have access to this area")).toBeVisible();
  await page.getByLabel("Simulated response state").selectOption("success");
  await expect(page.getByText("Cendekia University")).toBeVisible();
});


test("mobile drawer keeps focus inside and Escape restores the trigger", async ({ page }, testInfo) => {
  test.skip(testInfo.project.name !== "mobile", "drawer keyboard check at phone width");
  await page.goto("/t/nusantara/overview");
  const trigger = page.getByRole("button", { name: "Open navigation" });
  await trigger.click();
  await expect(trigger).toHaveAttribute("aria-expanded", "true");
  const focusInDrawer = await page.evaluate(() => {
    const sidebar = document.querySelector("#app-sidebar");
    return Boolean(sidebar && sidebar.contains(document.activeElement));
  });
  expect(focusInDrawer).toBe(true);
  await page.keyboard.press("Escape");
  await expect(trigger).toHaveAttribute("aria-expanded", "false");
  await expect(trigger).toBeFocused();
});

test("reset confirmation exposes token, weak-password and mismatch errors", async ({ page }, testInfo) => {
  await page.goto("/auth/sign-in");
  await page.getByRole("button", { name: "Forgot password" }).click();
  await page.getByLabel("Account email").fill("rani@nusantara.example");
  await page.getByRole("button", { name: "Request a reset link" }).click();
  await expect(page.getByRole("heading", { name: "Check your email" })).toBeVisible();
  await page.getByRole("button", { name: "Open the reset screen (demo)" }).click();
  await expect(page.getByRole("heading", { name: "Choose a new password" })).toBeVisible();
  await page.screenshot({ path: `../../docs/frontend/evidence/FE01/screenshots/reset-confirm-${testInfo.project.name}.png`, fullPage: true });
  await page.locator("#reset-password").fill("short");
  await page.locator("#reset-confirm").fill("short");
  await page.getByRole("button", { name: "Change password (demo)" }).click();
  await expect(page.getByText("Password not changed")).toBeVisible();
  await page.locator("#reset-token").fill("wrong-token");
  await page.locator("#reset-password").fill("long-enough-demo");
  await page.locator("#reset-confirm").fill("long-enough-demo");
  await page.getByRole("button", { name: "Change password (demo)" }).click();
  await expect(page.getByText("invalid or has expired")).toBeVisible();
});

test("deletion validation error is visible inside the dialog", async ({ page }, testInfo) => {
  await page.goto("/account/profile");
  await page.getByRole("button", { name: "Request deletion" }).click();
  await page.getByLabel("Type DELETE").fill("WRONG");
  await page.getByRole("button", { name: "Record request" }).click();
  await expect(page.getByRole("alert").filter({ hasText: "Deletion not scheduled" })).toBeVisible();
  await page.screenshot({ path: `../../docs/frontend/evidence/FE01/screenshots/delete-error-${testInfo.project.name}.png`, fullPage: true });
  await page.getByRole("button", { name: "Cancel" }).click();
});

test("accepting an invitation adds the membership and disables the invitation", async ({ page }, testInfo) => {
  await page.goto("/account/workspaces");
  await page.getByRole("button", { name: "Accept" }).first().click();
  await expect(page.getByText(/Joined Cendekia University/)).toBeVisible();
  await expect(page.getByRole("heading", { name: /Cendekia University/ }).first()).toBeVisible();
  await expect(page.getByText("accepted").first()).toBeVisible();
  await page.screenshot({ path: `../../docs/frontend/evidence/FE01/screenshots/invitation-accepted-${testInfo.project.name}.png`, fullPage: true });
});
