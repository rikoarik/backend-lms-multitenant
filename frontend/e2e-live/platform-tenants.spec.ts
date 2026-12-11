import { randomUUID } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";
import { apiBase, expectStatus, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, verifiedOwner,
} from "./verified-owners";

/**
 * PL-02 live verification: platform tenants (safe refs only).
 *
 * Proves against the real Go API through the real Next UI:
 * - a provisioned tenant appears in GET /platform/tenants as a safe ref
 *   (id/name/slug only; no lifecycle, plan, owner, seats or usage),
 * - a non-operator token is refused 403,
 * - the operator console lists the ref with — for unexposed metadata,
 *   keeps tenant detail honestly unselected/empty, and disables the
 *   scoped support-access request (no grant endpoint),
 * - search narrows the rendered table without widening access,
 * - ID locale renders the console at 390px without overflow.
 * No lifecycle suspend/resume is executed; no endpoint exists.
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

interface TenantRef {
  ID: string;
  Name: string;
  Slug: string;
}

test.describe("PL-02 platform tenants", () => {
  test.skip(!hasCredentials(verifiedOwner), "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });

  test("tenant ref lists with dashes; detail and grants stay empty", async ({ page, request }) => {
    const admin = platformCredentials();
    const suffix = randomUUID().slice(0, 6);
    const ownerAccount = requireCredentials(verifiedOwner);
    const ownerHeaders = await signIn(request, ownerAccount.email, ownerAccount.password);
    const slug = `live-pl02-${suffix}`;
    const name = `Live PL02 ${suffix}`;
    const provisioned = await request.post(`${apiBase()}/tenants/provision`, {
      headers: ownerHeaders,
      data: { organizationName: name, slug, preset: "school", ownerEmail: ownerAccount.email, branchName: "Main" },
    });
    expectStatus(provisioned, 201);

    const platformHeaders = await signIn(request, admin.email, admin.password);
    const tenantsResponse = await request.get(`${apiBase()}/platform/tenants`, { headers: platformHeaders });
    expectStatus(tenantsResponse, 200);
    const tenantsBody = await tenantsResponse.json();
    const tenants = ((tenantsBody.data ?? tenantsBody).tenants) as TenantRef[];
    const ours = tenants.find((tenant) => tenant.Slug === slug);
    expect(ours, "provisioned tenant is in the platform list").toMatchObject({ Name: name, Slug: slug });
    expect(Object.keys(ours ?? {}).sort()).toEqual(["ID", "Name", "Slug"]);

    // --- Non-operator refused ---------------------------------------------------
    const denied = await request.get(`${apiBase()}/platform/tenants`, { headers: ownerHeaders });
    expect(denied.status(), "tenant owner is not a platform operator").toBe(403);

    // --- Operator UI ------------------------------------------------------------
    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));

    await signInThroughUI(page, admin.email, admin.password);
    await page.goto("/platform/tenants");
    await expect(page.getByRole("heading", { name: /tenants/i }).first()).toBeVisible();
    await expect(page.getByText(name).first()).toBeVisible();
    await expect(page.getByText(slug).first()).toBeVisible();
    await expect(page.getByText(ours!.ID).first()).toBeVisible();
    // Unexposed lifecycle/plan/owner render as em dashes, never invented.
    await expect(page.locator("body")).toContainText("—");
    await expect(page.locator("body")).not.toContainText(ownerAccount.email);
    // No tenant VM/detail can be built from safe refs.
    await expect(page.getByText(/select a tenant to inspect/i)).toBeVisible();
    // Owner email is never unmasked in this build.
    await expect(page.getByText(/owner email is never unmasked/i)).toBeVisible();
    // Allowlist operator role is read-only: no support-grant request control
    // is rendered at all (no grant endpoint in this build).
    await expect(page.getByText(/read-only platform role/i).first()).toBeVisible();
    await expect(page.getByRole("button", { name: /request access/i })).toHaveCount(0);

    // Search narrows the table to our ref, then to nothing.
    await page.locator("#tenant-search").fill(slug);
    await expect(page.getByText(name).first()).toBeVisible();
    await page.locator("#tenant-search").fill(`no-match-${suffix}-zzz`);
    await expect(page.getByText(name).first()).toHaveCount(0);
    expect(pageErrors).toEqual([]);
  });

  test("ID locale renders the tenants console at 390px without overflow", async ({ page }) => {
    const admin = platformCredentials();

    await page.context().addCookies([{ name: "lms.locale", value: "id", domain: "127.0.0.1", path: "/" }]);
    await page.setViewportSize({ width: 390, height: 844 });
    await signInThroughUI(page, admin.email, admin.password);
    await page.goto("/platform/tenants");

    await expect(page.getByRole("heading", { name: /tenant/i }).first()).toBeVisible();

    const overflow = await page.evaluate(() => document.documentElement.scrollWidth);
    expect(overflow, `scrollWidth ${overflow} exceeds 390px viewport`).toBeLessThanOrEqual(390);
  });
});
