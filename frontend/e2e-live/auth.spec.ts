import { expect, test } from "@playwright/test";

test("shows inline sign-in and reset errors at desktop and phone widths", async ({ page }) => {
  let resetRequests = 0;
  let acknowledgeReset = false;
  await page.route("**/api/v1/auth/password-reset/request", async (route) => {
    resetRequests += 1;
    await route.fulfill(acknowledgeReset
      ? { status: 200, json: { data: { status: "sent_generic" } } }
      : { status: 503, json: { error: { code: "unavailable" } } });
  });

  for (const viewport of [{ width: 1440, height: 900 }, { width: 390, height: 844 }]) {
    await page.setViewportSize(viewport);
    await page.goto("/auth/sign-in");
    await expect(page.locator("[data-mode=live]")).toBeVisible();
    const email = page.locator("#signin-email");
    const password = page.locator("#signin-password");
    await page.getByRole("button", { name: "Continue", exact: true }).click();
    await expect(email).toBeFocused();
    await expect(email).toHaveAccessibleDescription("This field is required.");
    await expect(password).toHaveAccessibleDescription("This field is required.");

    await page.getByRole("button", { name: "Bahasa Indonesia" }).click();
    await expect(email).toHaveAccessibleDescription("Kolom ini wajib diisi.");
    await page.getByRole("button", { name: "English" }).click();
    await page.getByRole("button", { name: "Forgot password" }).click();
    const enterCode = page.getByRole("button", { name: "Enter a reset code" });
    const request = page.getByRole("button", { name: "Request a reset code" });
    const resetEmail = page.getByRole("textbox", { name: "Account email" });
    await expect(enterCode).toHaveCount(0);
    await resetEmail.fill("not-an-email");
    const before = resetRequests;
    await request.click();
    await expect(resetEmail).toBeFocused();
    await expect(resetEmail).toHaveAccessibleDescription("Enter a valid email address.");
    expect(resetRequests).toBe(before);

    acknowledgeReset = false;
    await resetEmail.fill("visitor@example.org");
    await request.click();
    await expect(page.getByRole("region", { name: "Authentication" }).getByRole("alert")).toContainText(/temporarily unavailable/);
    await expect(enterCode).toHaveCount(0);
    acknowledgeReset = true;
    await request.click();
    await expect(page.getByRole("heading", { name: "Check your email" })).toBeVisible();
    await enterCode.click();
    await expect(page.getByRole("textbox", { name: "Reset code" })).toHaveValue("");
    await page.getByRole("button", { name: "Change password", exact: true }).click();
    await expect(page.getByRole("textbox", { name: "Reset code" })).toBeFocused();
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(viewport.width);
  }
});
