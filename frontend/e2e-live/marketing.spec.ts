import { expect, test } from "@playwright/test";

test("keeps the landing visible while the plan catalogue loads, fails, and retries", async ({ page }) => {
  let releasePlans: () => void = () => {};
  const pending = new Promise<void>((resolve) => { releasePlans = resolve; });
  let catalogueAvailable = false;
  await page.route("**/api/v1/public/plans", async (route) => {
    await pending;
    if (!catalogueAvailable) {
      await route.fulfill({ status: 503, json: { error: { code: "unavailable" } } });
    } else {
      await route.fulfill({ status: 200, json: { data: { plans: [] } } });
    }
  });

  await page.goto("/");
  const heading = page.getByRole("heading", { level: 1 });
  const plans = page.locator("#plans");
  try {
    await expect(heading).toHaveText("One learning platform for every kind of organization.");
    await expect(heading).toBeVisible();
    await plans.scrollIntoViewIfNeeded();
    await expect(plans.getByRole("status")).toHaveText("Loading published plans…");
  } finally {
    releasePlans();
  }
  await expect(plans.getByRole("alert")).toContainText("Could not load the published plans.");
  await expect(heading).toBeVisible();
  catalogueAvailable = true;
  await plans.getByRole("button", { name: "Try again" }).click();
  await expect(plans.getByRole("status")).toContainText("No plans have been published yet.");
  await expect(heading).toBeVisible();
});
