import { expect, test, type Page } from "@playwright/test";

/** The language control sits in the header on wide screens and inside the menu on narrow ones. */
async function openMenuIfNeeded(page: Page) {
  const switcher = page.getByRole("button", { name: "Bahasa Indonesia" }).first();
  if (await switcher.isVisible().catch(() => false)) return;
  const menu = page.getByRole("button", { name: "Open navigation menu" });
  if (await menu.isVisible().catch(() => false)) {
    await menu.click();
    await expect(page.getByRole("button", { name: "Close navigation menu" })).toBeVisible();
  }
}

test.describe("interface language", () => {
  test("public site switches to Indonesian, sets lang and persists after reload", async ({ page }) => {
    await page.goto("/");
    await expect(page.locator("html")).toHaveAttribute("lang", "en");

    await openMenuIfNeeded(page);
    await page.getByRole("button", { name: "Bahasa Indonesia" }).first().click();

    await expect(page.locator("html")).toHaveAttribute("lang", "id");
    await expect(page.getByRole("link", { name: "Masuk" }).first()).toBeVisible();
    await expect(page.getByRole("link", { name: "Mulai uji coba" }).first()).toBeVisible();

    // The cookie choice survives a full reload of the public site at every width.
    await page.reload();
    await expect(page.locator("html")).toHaveAttribute("lang", "id");
    await openMenuIfNeeded(page);
    await expect(page.getByRole("link", { name: "Masuk" }).first()).toBeVisible();
  });

  test("workspace shell is Indonesian and the choice survives navigation", async ({ page }) => {
    await page.goto("/t/nusantara/overview");
    await openMenuIfNeeded(page);
    await expect(page.getByRole("button", { name: "Bahasa Indonesia" }).first()).toBeVisible();
    await page.getByRole("button", { name: "Bahasa Indonesia" }).first().click();

    // The topbar profile link is present in every workspace mode and viewport.
    await expect(page.getByRole("link", { name: "Akun dan preferensi" }).first()).toBeVisible();
    await expect(page.locator("html")).toHaveAttribute("lang", "id");

    // Visible shell chrome on every width: the language group and the profile link.
    await expect(page.getByRole("group", { name: "Bahasa antarmuka" }).first()).toBeVisible();
    await expect(page.getByRole("link", { name: "Akun dan preferensi" }).first()).toBeVisible();

    await page.goto("/t/nusantara/organization/members");
    await expect(page.locator("html")).toHaveAttribute("lang", "id");
    // Page-level copy is localized too (PageHeader title "Members" -> "Anggota").
    await expect(page.getByRole("heading", { level: 1, name: "Anggota" }).first()).toBeVisible();
  });

  test("account preference selects the interface language", async ({ page }) => {
    await page.goto("/account/profile");
    await page.getByRole("combobox", { name: "Interface language" }).click();
    await page.getByRole("option", { name: "Bahasa Indonesia" }).click();
    await expect(page.locator("html")).toHaveAttribute("lang", "id");
    await expect(page.getByRole("link", { name: "Ruang kerja" }).first()).toBeVisible();
  });
});
