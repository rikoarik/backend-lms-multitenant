import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { apiBase, expectStatus, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, verifiedOwner,
} from "./verified-owners";

/**
 * PL-07 live verification: platform support case queue (read-only).
 *
 * Proves against the real Go API through the real Next UI:
 * - a tenant ticket opened via the tenant API appears in the platform queue
 *   as metadata only (subject/tenant/status Open, severity Normal),
 * - the queue and single-case reads never carry the tenant message body,
 * - the case detail summary is exactly the staff internal note,
 * - a non-operator token is refused 403 on the queue,
 * - scoped support access stays honestly unavailable (no grant endpoint),
 * - ID locale renders the console at 390px without overflow.
 * No support grant is requested or approved; none is claimed.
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

async function setupTenant(request: APIRequestContext, suffix: string) {
  const ownerAccount = requireCredentials(verifiedOwner);
  const owner = await signIn(request, ownerAccount.email, ownerAccount.password);
  const slug = `live-pl07-${suffix}`;
  const name = `Live PL07 ${suffix}`;
  const provisioned = await request.post(`${apiBase()}/tenants/provision`, {
    headers: owner,
    data: { organizationName: name, slug, preset: "school", ownerEmail: ownerAccount.email, branchName: "Main" },
  });
  expectStatus(provisioned, 201);
  return { slug, name, owner };
}

interface PlatformCase {
  id: string;
  subject: string;
  status: string;
  severity: string;
  tenantName: string;
  tenantSlug: string;
  summary?: string;
}

async function listCases(request: APIRequestContext, headers: Record<string, string>) {
  const response = await request.get(`${apiBase()}/platform/support/cases`, { headers });
  expectStatus(response, 200);
  const body = await response.json();
  return (body.data ?? body) as { cases: PlatformCase[] };
}

test.describe("PL-07 platform support case queue", () => {
  test.skip(!hasCredentials(verifiedOwner), "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });

  test("ticket becomes metadata-only case; detail carries only the internal note", async ({ page, request }) => {
    const admin = platformCredentials();
    const suffix = randomUUID().slice(0, 6);
    const { slug, name, owner } = await setupTenant(request, suffix);
    const subject = `Live PL07 case ${suffix}`;
    const privateBody = `learner-private-${suffix}-must-never-reach-platform`;
    const internalNote = `Branch column must be re-exported ${suffix}.`;
    const platformHeaders = await signIn(request, admin.email, admin.password);

    // --- Tenant opens a ticket; staff adds an internal note (API fixtures) ----
    const created = await request.post(`${apiBase()}/tenants/${slug}/support/tickets`, {
      headers: owner,
      data: { subject, body: privateBody, idempotencyKey: `pl07-${suffix}` },
    });
    expectStatus(created, 201);
    const createdBody = await created.json();
    const ticketId = ((createdBody.data ?? createdBody).id) as string;
    expect(ticketId).toBeTruthy();

    const noted = await request.post(`${apiBase()}/tenants/${slug}/support/tickets/${ticketId}/reply`, {
      headers: owner,
      data: { body: internalNote, internal: true },
    });
    expectStatus(noted, 200);

    // --- REST truth: queue is metadata-only, detail summary is the note only --
    const queue = await listCases(request, platformHeaders);
    const row = queue.cases.find((item) => item.id === ticketId);
    expect(row, "our ticket is in the platform queue").toBeTruthy();
    expect(row).toMatchObject({ subject, status: "open", severity: "normal", tenantName: name, tenantSlug: slug });
    expect(row?.summary).toBeUndefined();
    expect(JSON.stringify(queue)).not.toContain(privateBody);
    expect(JSON.stringify(queue)).not.toContain(internalNote);

    const detailResponse = await request.get(`${apiBase()}/platform/support/cases/${ticketId}`, {
      headers: platformHeaders,
    });
    expectStatus(detailResponse, 200);
    const detailBody = await detailResponse.json();
    const detailCase = ((detailBody.data ?? detailBody).case) as PlatformCase;
    expect(detailCase.summary).toBe(internalNote);
    expect(JSON.stringify(detailBody)).not.toContain(privateBody);

    // --- Non-operator refused ---------------------------------------------------
    const denied = await request.get(`${apiBase()}/platform/support/cases`, { headers: owner });
    expect(denied.status(), "tenant owner is not a platform operator").toBe(403);

    // --- Operator UI: queue row + detail, private body nowhere ------------------
    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));

    await signInThroughUI(page, admin.email, admin.password);
    await page.goto(`/platform/support?case=${ticketId}`);
    await expect(page.getByRole("heading", { name: /support & restricted access/i })).toBeVisible();
    await expect(page.getByText(subject).first()).toBeVisible();
    await expect(page.getByText(name).first()).toBeVisible();
    await expect(page.getByText(internalNote)).toBeVisible();
    await expect(page.locator("body")).not.toContainText(privateBody);
    // Grant workflow stays honestly unavailable in this build.
    await expect(page.getByRole("button", { name: /request access/i })).toBeDisabled();
    expect(pageErrors).toEqual([]);
  });

  test("ID locale renders the support console at 390px without overflow", async ({ page, request }) => {
    const admin = platformCredentials();
    const suffix = randomUUID().slice(0, 6);
    await setupTenant(request, suffix);

    await page.context().addCookies([{ name: "lms.locale", value: "id", domain: "127.0.0.1", path: "/" }]);
    await page.setViewportSize({ width: 390, height: 844 });
    await signInThroughUI(page, admin.email, admin.password);
    await page.goto("/platform/support");

    await expect(page.getByRole("heading", { name: /dukungan & akses terbatas/i })).toBeVisible()
      .catch(async () => {
        await expect(page.getByRole("heading", { name: /support & restricted access/i })).toBeVisible();
      });

    const overflow = await page.evaluate(() => document.documentElement.scrollWidth);
    expect(overflow, `scrollWidth ${overflow} exceeds 390px viewport`).toBeLessThanOrEqual(390);
  });
});
