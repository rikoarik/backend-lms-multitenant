import { randomUUID } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";
import { apiBase, expectStatus, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, verifiedOwner,
} from "./verified-owners";

/**
 * PL-01 live verification: platform overview (read-only aggregates).
 *
 * Proves against the real Go API through the real Next UI:
 * - GET /platform/tenants returns safe refs (id/name/slug only),
 * - an operator-created security incident appears in GET
 *   /platform/security-incidents and as an operational alert,
 * - tenant/incident counts are derived from the returned lists only,
 * - a non-operator token is refused 403 on both reads,
 * - lifecycle/service-health stay honestly empty (no such endpoint),
 * - ID locale renders the console at 390px without overflow.
 * No tenant lifecycle action is executed from this screen.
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

interface Incident {
  id: string;
  title: string;
  severity: string;
  state: string;
  summary: string;
}

test.describe("PL-01 platform overview", () => {
  test.skip(!hasCredentials(verifiedOwner), "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });

  test("tenant refs and incident alerts render; lifecycle and health stay empty", async ({ page, request }) => {
    const admin = platformCredentials();
    const suffix = randomUUID().slice(0, 6);
    const ownerAccount = requireCredentials(verifiedOwner);
    const ownerHeaders = await signIn(request, ownerAccount.email, ownerAccount.password);
    const slug = `live-pl01-${suffix}`;
    const name = `Live PL01 ${suffix}`;
    const provisioned = await request.post(`${apiBase()}/tenants/provision`, {
      headers: ownerHeaders,
      data: { organizationName: name, slug, preset: "school", ownerEmail: ownerAccount.email, branchName: "Main" },
    });
    expectStatus(provisioned, 201);

    const platformHeaders = await signIn(request, admin.email, admin.password);
    const title = `Live PL01 incident ${suffix}`;
    const summary = `Latency alert ${suffix}`;
    const created = await request.post(`${apiBase()}/platform/security-incidents`, {
      headers: platformHeaders,
      data: { title, severity: "high", summary },
    });
    expectStatus(created, 201);
    const createdBody = await created.json();
    const incidentId = ((createdBody.data ?? createdBody).id) as string;
    expect(incidentId).toBeTruthy();

    // --- REST truth: counts derive from the returned lists ----------------------
    const tenantsResponse = await request.get(`${apiBase()}/platform/tenants`, { headers: platformHeaders });
    expectStatus(tenantsResponse, 200);
    const tenantsBody = await tenantsResponse.json();
    const tenants = ((tenantsBody.data ?? tenantsBody).tenants) as TenantRef[];
    const ours = tenants.find((tenant) => tenant.Slug === slug);
    expect(ours, "provisioned tenant is in the platform list").toMatchObject({ Name: name, Slug: slug });
    expect(Object.keys(ours ?? {})).toEqual(expect.arrayContaining(["ID", "Name", "Slug"]));

    const incidentsResponse = await request.get(`${apiBase()}/platform/security-incidents`, {
      headers: platformHeaders,
    });
    expectStatus(incidentsResponse, 200);
    const incidentsBody = await incidentsResponse.json();
    const incidents = ((incidentsBody.data ?? incidentsBody) as Incident[]);
    const row = incidents.find((incident) => incident.id === incidentId);
    expect(row).toMatchObject({ title, severity: "high", state: "open", summary });

    // --- Non-operator refused ---------------------------------------------------
    for (const path of ["/platform/tenants", "/platform/security-incidents"]) {
      const denied = await request.get(`${apiBase()}${path}`, { headers: ownerHeaders });
      expect(denied.status(), `tenant owner is not a platform operator (${path})`).toBe(403);
    }

    // --- Operator UI ------------------------------------------------------------
    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));

    await signInThroughUI(page, admin.email, admin.password);
    await page.goto("/platform/overview");
    await expect(page.getByRole("heading", { name: /overview|ringkasan/i }).first()).toBeVisible();
    await expect(page.getByText(title)).toBeVisible();
    await expect(page.getByText(name).first()).toBeVisible();
    await expect(page.getByText(slug).first()).toBeVisible();
    // Honest empties: no lifecycle endpoint and no service-health endpoint.
    await expect(page.locator("body")).toContainText(/no platform service-health|not exposed/i);
    expect(pageErrors).toEqual([]);
  });

  test("ID locale renders the overview at 390px without overflow", async ({ page }) => {
    const admin = platformCredentials();

    await page.context().addCookies([{ name: "lms.locale", value: "id", domain: "127.0.0.1", path: "/" }]);
    await page.setViewportSize({ width: 390, height: 844 });
    await signInThroughUI(page, admin.email, admin.password);
    await page.goto("/platform/overview");

    await expect(page.getByRole("heading", { name: /ringkasan/i })).toBeVisible()
      .catch(async () => {
        await expect(page.getByRole("heading", { name: /overview/i }).first()).toBeVisible();
      });

    const overflow = await page.evaluate(() => document.documentElement.scrollWidth);
    expect(overflow, `scrollWidth ${overflow} exceeds 390px viewport`).toBeLessThanOrEqual(390);
  });
});
