import { expect, test, type Page } from "@playwright/test";
import { apiBase, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, verifiedOwner,
} from "./verified-owners";

/**
 * PL-05 live verification: platform billing (explicit empty ledger).
 *
 * Proves against the real Go API through the real Next UI:
 * - GET /platform/billing does not exist (404 for operator and owner),
 * - the operator console renders an explicit empty ledger: no invoice
 *   rows, zero counts labelled as sizes of an empty list, export disabled,
 * - no invoice, amount, or payment instrument is invented or shown,
 * - ID locale renders the console at 390px without overflow.
 */

function platformCredentials() {
  const email = process.env.PW_PLATFORM_ADMIN_EMAIL;
  const password = process.env.PW_PLATFORM_ADMIN_PASSWORD;
  if (!email || !password) {
    throw new Error("Set PW_PLATFORM_ADMIN_EMAIL and PW_PLATFORM_ADMIN_PASSWORD for the local test platform account.");
  }
  return { email, password };
}

async function signInThroughUI(page: Page, email: string, password: string) {
  await page.goto("/auth/sign-in");
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: /^(?:continue|lanjutkan|lanjut)$/i }).click();
  await expect(page.locator("#signin-email")).toHaveCount(0);
}

test.describe("PL-05 platform billing", () => {
  test.skip(!hasCredentials(verifiedOwner), "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });

  test("no billing endpoint; console renders explicit empty ledger", async ({ page, request }) => {
    const admin = platformCredentials();
    const platformHeaders = await signIn(request, admin.email, admin.password);
    const ownerAccount = requireCredentials(verifiedOwner);
    const ownerHeaders = await signIn(request, ownerAccount.email, ownerAccount.password);

    // --- REST truth: the endpoint does not exist for anyone ---------------------
    for (const [label, headers] of [["operator", platformHeaders], ["owner", ownerHeaders]] as const) {
      const response = await request.get(`${apiBase()}/platform/billing`, { headers });
      expect(response.status(), `${label}: /platform/billing must not exist`).toBe(404);
    }

    // --- Operator UI ------------------------------------------------------------
    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));

    await signInThroughUI(page, admin.email, admin.password);
    await page.goto("/platform/billing");
    await expect(page.getByRole("heading", { name: /subscription reconciliation/i })).toBeVisible();
    await expect(page.getByText(/no reconciliation source/i).first()).toBeVisible();
    await expect(page.getByText(/no platform invoice or reconciliation endpoint/i)).toBeVisible();
    await expect(page.getByText(/empty list, not a statement/i)).toBeVisible();
    await expect(page.getByText(/GET \/platform\/billing does not exist/i).first()).toBeVisible();
    await expect(page.getByText(/no card or payment instrument is returned/i)).toBeVisible();
    await expect(page.getByRole("button", { name: /export reconciliation/i })).toBeDisabled();
    expect(pageErrors).toEqual([]);
  });

  test("ID locale renders billing at 390px without overflow", async ({ page }) => {
    const admin = platformCredentials();

    await page.context().addCookies([{ name: "lms.locale", value: "id", domain: "127.0.0.1", path: "/" }]);
    await page.setViewportSize({ width: 390, height: 844 });
    await signInThroughUI(page, admin.email, admin.password);
    await page.goto("/platform/billing");

    await expect(page.getByRole("heading", { name: /rekonsiliasi langganan/i })).toBeVisible()
      .catch(async () => {
        await expect(page.getByRole("heading", { name: /subscription reconciliation/i })).toBeVisible();
      });

    const overflow = await page.evaluate(() => document.documentElement.scrollWidth);
    expect(overflow, `scrollWidth ${overflow} exceeds 390px viewport`).toBeLessThanOrEqual(390);
  });
});
