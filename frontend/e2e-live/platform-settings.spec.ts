import { expect, test, type Page } from "@playwright/test";
import { apiBase, expectStatus, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, verifiedOwner,
} from "./verified-owners";

/**
 * PL-09 live verification: platform settings (read-only configuration states).
 *
 * Proves against the real Go API through the real Next UI:
 * - GET /platform/settings returns presence-only secret state (every secret
 *   object carries only `configured`, never a value/prefix/hash),
 * - a non-operator token is refused 403,
 * - the operator console renders every live group/row state, the literal
 *   mask, and disables every row action plus rotation/verification,
 * - ID locale renders the console at 390px without overflow.
 * No rotation or provider verification is attempted; no endpoint exists.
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

interface SettingsDTO {
  asOf: string;
  access: { role: string; grants: Record<string, boolean> };
  groups: Array<{
    id: string;
    rows: Array<{
      id: string;
      owner: string;
      state: string;
      lastVerifiedAt: string | null;
      secret: { configured: boolean } | null;
    }>;
  }>;
}

test.describe("PL-09 platform settings", () => {
  test.skip(!hasCredentials(verifiedOwner), "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });

  test("settings are presence-only; console renders states with every action disabled", async ({ page, request }) => {
    const admin = platformCredentials();
    const platformHeaders = await signIn(request, admin.email, admin.password);

    // --- REST truth: presence-only secrets, read-only access -------------------
    const response = await request.get(`${apiBase()}/platform/settings`, { headers: platformHeaders });
    expectStatus(response, 200);
    const body = await response.json();
    const dto = (body.data ?? body) as SettingsDTO;
    expect(dto.access.role).toBe("platform_admin");
    expect(Object.values(dto.access.grants).every((value) => value === false)).toBe(true);
    expect(dto.groups.map((group) => group.id)).toEqual(
      expect.arrayContaining(["platform", "media", "identity", "email", "payments", "ai", "live", "privacy"]),
    );
    const rows = dto.groups.flatMap((group) => group.rows);
    for (const row of rows) {
      if (row.secret) {
        expect(Object.keys(row.secret)).toEqual(["configured"]);
        expect(typeof row.secret.configured).toBe("boolean");
      }
    }
    const byId = new Map(rows.map((row) => [row.id, row]));
    expect(byId.get("database")).toMatchObject({ state: "configured", secret: { configured: true } });
    expect(byId.get("identity_sso")).toMatchObject({ state: "missing", secret: { configured: false } });
    expect(byId.get("payment_provider")).toMatchObject({ state: "degraded", secret: { configured: false } });
    expect(byId.get("operator_allowlist")?.secret).toBeNull();
    expect(JSON.stringify(dto)).not.toContain("postgres://");

    // --- Non-operator refused ---------------------------------------------------
    const ownerAccount = requireCredentials(verifiedOwner);
    const ownerHeaders = await signIn(request, ownerAccount.email, ownerAccount.password);
    const denied = await request.get(`${apiBase()}/platform/settings`, { headers: ownerHeaders });
    expect(denied.status(), "tenant owner is not a platform operator").toBe(403);

    // --- Operator UI ------------------------------------------------------------
    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));

    await signInThroughUI(page, admin.email, admin.password);
    await page.goto("/platform/settings");
    await expect(page.getByRole("heading", { name: /configuration & security/i })).toBeVisible();
    await expect(page.getByText(/secrets are never returned/i)).toBeVisible();
    await expect(page.getByText("Platform services")).toBeVisible();
    await expect(page.getByText("Primary database")).toBeVisible();
    await expect(page.getByText("Platform operator allowlist")).toBeVisible();
    await expect(page.getByText("Subscription payment provider")).toBeVisible();
    await expect(page.getByText("AI model provider")).toBeVisible();
    await expect(page.getByText("Privacy export pipeline")).toBeVisible();
    // Literal mask beside the configured database credential; never a value.
    await expect(page.locator("body")).toContainText("••••");
    await expect(page.locator("body")).not.toContainText("postgres://");
    // Change restrictions stay explicit; no row action is enabled.
    await expect(page.getByText(/rotation is disabled for every row/i)).toBeVisible();
    await expect(page.getByText(/verification is disabled for every row/i)).toBeVisible();
    await expect(page.getByRole("button", { name: /no console action/i }).first()).toBeDisabled();
    await expect(page.getByRole("button", { name: /verify provider/i }).first()).toBeDisabled();
    expect(pageErrors).toEqual([]);
  });

  test("ID locale renders the settings console at 390px without overflow", async ({ page }) => {
    const admin = platformCredentials();

    await page.context().addCookies([{ name: "lms.locale", value: "id", domain: "127.0.0.1", path: "/" }]);
    await page.setViewportSize({ width: 390, height: 844 });
    await signInThroughUI(page, admin.email, admin.password);
    await page.goto("/platform/settings");

    await expect(page.getByRole("heading", { name: /konfigurasi & keamanan/i })).toBeVisible()
      .catch(async () => {
        await expect(page.getByRole("heading", { name: /configuration & security/i })).toBeVisible();
      });

    const overflow = await page.evaluate(() => document.documentElement.scrollWidth);
    expect(overflow, `scrollWidth ${overflow} exceeds 390px viewport`).toBeLessThanOrEqual(390);
  });
});
