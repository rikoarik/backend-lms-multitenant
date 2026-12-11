import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { apiBase, provisionWorkspace, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, verifiedOwner,
} from "./verified-owners";

/**
 * SY-01/SY-02 live verification: system access and recovery screens.
 *
 * These screens are sessionless by design (they render when a request
 * already failed), so the live loaders in `modules/system.ts` return
 * static copy with no invented server facts. Proves against the real
 * served bundle:
 * - signed-out access variants render with the details disclosure
 *   closed, preview-scenario links switch the reason, and unknown
 *   reasons fall back to the first variant;
 * - signed-in recovery variants render steps/diagnostics, tenant
 *   hrefs resolve against the active workspace (never `/t/…/`; a
 *   signed-out tenant href falls back to "Switch workspace"),
 *   retry/reconnect actions are disabled live with their reason
 *   (the demo-preview transition must not run in live mode), while
 *   update-required reloads the current build;
 * - EN/ID landing pages expose no status/gallery links;
 * - ID locale renders at 390px without overflow.
 */

interface StatusFixture {
  slug: string;
  orgName: string;
  email: string;
  password: string;
}

async function setupFixture(request: APIRequestContext): Promise<StatusFixture> {
  const suffix = randomUUID().slice(0, 8);
  const slug = `live-sy-${suffix}`;
  const orgName = `Live SY ${suffix}`;
  const account = requireCredentials(verifiedOwner);
  const headers = await signIn(request, account.email, account.password);
  await provisionWorkspace(request, headers, slug, orgName);
  return { slug, orgName, email: account.email, password: account.password };
}

async function signInUi(page: Page, email: string, password: string) {
  await page.goto("/auth/sign-in");
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: /^(?:continue|lanjutkan|lanjut)$/i }).click();
  await expect(page).toHaveURL(/\/account\/workspaces$/);
}

async function openTenant(page: Page, fixture: StatusFixture) {
  const membership = page.getByRole("article").filter({ hasText: fixture.orgName });
  await membership.getByRole("button", { name: /open workspace|buka ruang kerja/i }).click();
  await expect(page).toHaveURL(new RegExp(`/t/${fixture.slug}/`));
}

async function expectNoStatusLinks(page: Page) {
  await page.goto("/");
  await expect(page.locator(
    'a[href^="/status/access"], a[href^="/status/recovery"], a[href^="/dev/gallery"]',
  )).toHaveCount(0);
}

test.describe("SY-01 access and SY-02 recovery status screens", () => {
  test.skip(!hasCredentials(verifiedOwner), "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });

  test("signed-out access variants stay compact with closed disclosure", async ({ page }) => {
    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));

    await page.goto("/status/access?reason=no_access");
    const panel = page.getByRole("region", {
      name: "This workspace is not available to your account",
    });
    await expect(panel).toBeVisible();
    await expect(panel.getByText("No active membership", { exact: true })).toBeHidden();
    await panel.getByText("Access details", { exact: true }).click();
    await expect(panel.getByText("No active membership", { exact: true })).toBeVisible();
    await expect(panel.getByText(
      "For privacy, this page does not reveal whether the resource exists.",
    )).toBeVisible();

    await panel.getByText("Preview scenarios").click();
    await panel.getByRole("link", { name: "Quota reached", exact: true }).click();
    await expect(page).toHaveURL(/\/status\/access\?reason=quota$/);
    await expect(page.getByRole("heading", {
      name: "A plan limit was reached for this period",
    })).toBeVisible();
    // Signed out, a tenant-scoped href resolves to the workspace picker.
    await expect(page.getByRole("link", { name: "Switch workspace" }))
      .toHaveAttribute("href", "/account/workspaces");

    await page.goto("/status/access?reason=bogus");
    await expect(page.getByRole("heading", {
      name: "This workspace is not available to your account",
    })).toBeVisible();
    await page.goto("/status/recovery?reason=bogus");
    await expect(page.getByRole("heading", { name: "You are offline" })).toBeVisible();

    await expectNoStatusLinks(page);
    expect(pageErrors).toEqual([]);
  });

  test("signed-in recovery variants resolve tenant links; live retry stays disabled", async ({
    page, request,
  }) => {
    const fixture = await setupFixture(request);
    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));

    await signInUi(page, fixture.email, fixture.password);
    await openTenant(page, fixture);

    await page.goto("/status/recovery?reason=offline");
    await expect(page.getByRole("heading", { name: "You are offline" })).toBeVisible();
    await expect(page.getByText(new RegExp(fixture.orgName)).first()).toBeVisible();
    await expect(page.getByRole("list", { name: /recovery steps/i })).toBeVisible();
    await expect(page.getByText("Unreachable", { exact: true })).toBeVisible();
    // Live mode must not run the demo-preview transition or fake recovery.
    await expect(page.getByRole("button", { name: "Try to reconnect" })).toBeDisabled();
    await expect(page.getByRole("button", { name: /recovered \(demo\)/i })).toHaveCount(0);
    await expect(page.getByText(/preview transition completed/i)).toHaveCount(0);

    await page.goto("/status/recovery?reason=error");
    await expect(page.getByRole("heading", {
      name: "Something went wrong while loading this area",
    })).toBeVisible();
    await expect(page.getByRole("link", { name: "Return to workspace" }))
      .toHaveAttribute("href", `/t/${fixture.slug}/overview`);
    await expect(page.getByRole("button", { name: "Try again" })).toBeDisabled();

    await page.goto("/status/recovery?reason=reconnect");
    await expect(page.getByRole("heading", {
      name: "Reconnecting to the live room",
    })).toBeVisible();
    await expect(page.getByRole("link", { name: "Leave and return later" }))
      .toHaveAttribute("href", `/t/${fixture.slug}/learn/schedule`);
    await expect(page.getByRole("link", { name: "Reconnect now" })).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Reconnect now" })).toBeDisabled();

    await page.goto("/status/recovery?reason=not_found");
    await expect(page.getByRole("heading", {
      name: "We could not find that page",
    })).toBeVisible();
    await expect(page.getByRole("link", { name: "Return to workspace" }))
      .toHaveAttribute("href", `/t/${fixture.slug}/learn`);
    await expect(page.getByRole("link", { name: "Go to account" }))
      .toHaveAttribute("href", "/account/profile");

    await page.goto("/status/recovery?reason=update_required");
    await expect(page.getByRole("heading", {
      name: "This version is no longer supported",
    })).toBeVisible();
    await page.getByRole("button", { name: "Reload application" }).click();
    await expect(page.getByRole("heading", {
      name: "This version is no longer supported",
    })).toBeVisible();
    await expect(page.getByRole("button", { name: /recovered \(demo\)/i })).toHaveCount(0);

    await page.goto("/status/recovery?reason=offline");
    await page.getByRole("link", { name: "Request failed", exact: true }).click();
    await expect(page.getByRole("heading", {
      name: "Something went wrong while loading this area",
    })).toBeVisible();

    await expectNoStatusLinks(page);
    expect(pageErrors).toEqual([]);
  });

  test("ID locale status screens at 390px without overflow", async ({ page }) => {
    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await page.context().addCookies([{
      name: "lms.locale", value: "id", domain: "127.0.0.1", path: "/",
    }]);
    await page.setViewportSize({ width: 390, height: 844 });

    await page.goto("/status/access?reason=quota");
    await expect(page.getByRole("heading", {
      name: "Batas paket periode ini telah tercapai",
    })).toBeVisible();
    await expect(page.getByText(
      "Halaman ini tidak menampilkan angka penggunaan terkini.",
    )).toBeHidden();
    await page.getByText("Detail akses", { exact: true }).click();
    await expect(page.getByText(
      "Halaman ini tidak menampilkan angka penggunaan terkini.",
    )).toBeVisible();
    let overflow = await page.evaluate(() => document.documentElement.scrollWidth);
    expect(overflow, `scrollWidth ${overflow} exceeds 390px viewport`).toBeLessThanOrEqual(390);

    await page.goto("/status/recovery?reason=offline");
    await expect(page.getByRole("heading", { name: "Anda sedang offline" })).toBeVisible();
    await expect(page.getByText("Coba sambung ulang").first()).toBeVisible();
    overflow = await page.evaluate(() => document.documentElement.scrollWidth);
    expect(overflow, `scrollWidth ${overflow} exceeds 390px viewport`).toBeLessThanOrEqual(390);

    await expectNoStatusLinks(page);
    expect(pageErrors).toEqual([]);
  });
});
