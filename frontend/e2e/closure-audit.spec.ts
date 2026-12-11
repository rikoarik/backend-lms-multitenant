import { readFileSync } from "node:fs";
import { join } from "node:path";
import { expect, test } from "@playwright/test";

interface Family {
  id: string;
  route: string;
  package: string;
}

const registry = JSON.parse(
  readFileSync(join(__dirname, "../lib/screen-registry.json"), "utf8"),
) as { families: Family[] };

function urlFor(route: string): string {
  return route
    .replace(":slug", "nusantara")
    .replace(":courseId", "demo-course")
    .replace(":offeringId", "demo-offering")
    .replace(":lessonId", "demo-lesson")
    .replace(":assessmentId", "demo-assessment")
    .replace(":assignmentId", "demo-assignment")
    .replace(":sessionId", "demo-live")
    .replace(":token", "demo-token");
}

test.describe("96-route closure audit (desktop)", () => {
  test("every registered route renders without a server error", async ({ page }, testInfo) => {
    test.skip(testInfo.project.name !== "desktop", "run once");
    test.setTimeout(120_000);
    const failures: string[] = [];
    for (const family of registry.families) {
      const response = await page.goto(urlFor(family.route), { waitUntil: "domcontentloaded" });
      if (!response || response.status() >= 400) {
        failures.push(`${family.id} ${family.route} -> HTTP ${response?.status() ?? "no response"}`);
        continue;
      }
      await expect(page.locator("main"), `${family.id}: main landmark`).toBeVisible({ timeout: 3000 }).catch(() => {
        failures.push(`${family.id}: no main landmark`);
      });
      const body = await page.locator("body").innerText();
      if (/Application error|Unhandled Runtime Error/i.test(body)) failures.push(`${family.id}: error screen`);
    }
    expect(failures, failures.join("\n")).toEqual([]);
  });
});

const A11Y_ROUTES = [
  "/",
  "/auth/sign-in",
  "/account/workspaces",
  "/onboarding/setup",
  "/status/access",
  "/t/nusantara/overview",
  "/dev/gallery",
];

test.describe("baseline accessibility and layout", () => {
  for (const route of A11Y_ROUTES) {
    test(`a11y baseline ${route}`, async ({ page }) => {
      await page.goto(route);
      await expect(page.locator("main")).toBeVisible();
      await expect(page.locator("h1")).toHaveCount(1);

      const unnamed = await page.evaluate(() =>
        Array.from(document.querySelectorAll("button")).filter((button) => {
          const text = (button.textContent ?? "").trim();
          return !text && !button.getAttribute("aria-label") && !button.getAttribute("title");
        }).length,
      );
      expect(unnamed, "buttons without an accessible name").toBe(0);

      const unlabeled = await page.evaluate(() =>
        Array.from(document.querySelectorAll("input, select, textarea")).filter((control) => {
          const element = control as HTMLInputElement;
          if (element.type === "hidden") return false;
          if (element.getAttribute("aria-label") || element.getAttribute("aria-labelledby")) return false;
          return !element.id || !document.querySelector(`label[for="${CSS.escape(element.id)}"]`);
        }).length,
      );
      expect(unlabeled, "form controls without a label").toBe(0);

      const missingAlt = await page.evaluate(
        () => Array.from(document.querySelectorAll("img")).filter((image) => !image.hasAttribute("alt")).length,
      );
      expect(missingAlt, "images without alt").toBe(0);

      const overflow = await page.evaluate(() => {
        const root = document.documentElement;
        return root.scrollWidth - root.clientWidth;
      });
      expect(overflow, "page-level horizontal overflow").toBeLessThanOrEqual(1);
    });
  }

  test("skip link is the first keyboard stop", async ({ page }) => {
    await page.goto("/t/nusantara/overview");
    await page.keyboard.press("Tab");
    await expect(page.getByRole("link", { name: "Skip to main content" })).toBeFocused();
  });
});
