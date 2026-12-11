import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { apiBase, expectStatus, provisionWorkspace, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, secondVerifiedOwner, verifiedOwner,
} from "./verified-owners";

/**
 * TN-08 live verification: tenant usage & add-ons.
 *
 * Proves against the real Go API through the real Next UI:
 * - no tenant metering endpoint exists: GET /billing/usage, /usage,
 *   /metering and /billing all return 404 for owner, learner and
 *   non-member (the only usage read is per-module AI usage, which is
 *   403 without the AI module and 404 for a non-member);
 * - the TN-08 loader therefore makes no metering call and renders the
 *   honest empty state: no quota counters (never a fake zero),
 *   `Resets —`, Purchase overage disabled with its reason, the
 *   hard-limits alert, add-on purchase disabled, and the measurement
 *   notes;
 * - a learner sees the same read-only empty state;
 * - ID locale renders at 390px without overflow.
 */

interface UsageFixture {
  slug: string;
  orgName: string;
  ownerHeaders: Record<string, string>;
  learnerEmail: string;
  learnerPassword: string;
  learnerHeaders: Record<string, string>;
}

async function setupFixture(request: APIRequestContext): Promise<UsageFixture> {
  const suffix = randomUUID().slice(0, 8);
  const slug = `live-tn08-${suffix}`;
  const orgName = `Live TN08 ${suffix}`;
  const account = requireCredentials(verifiedOwner);
  const ownerHeaders = await signIn(request, account.email, account.password);
  await provisionWorkspace(request, ownerHeaders, slug, orgName);

  const learnerEmail = `tn08-learner-${suffix}@example.test`;
  const learnerPassword = `test-password-${suffix}`;
  const invite = await request.post(`${apiBase()}/tenants/${slug}/invites`, {
    headers: ownerHeaders, data: { email: learnerEmail, role: "learner" },
  });
  expectStatus(invite, 201);
  const { data: inviteData } = await invite.json() as {
    data: { invitationId: string; token: string };
  };
  expectStatus(await request.post(`${apiBase()}/auth/register`, {
    data: { email: learnerEmail, password: learnerPassword, displayName: "TN08 learner" },
  }), 201);
  const learnerHeaders = await signIn(request, learnerEmail, learnerPassword);
  expectStatus(await request.post(`${apiBase()}/tenant-invitations/accept`, {
    headers: learnerHeaders, data: { token: inviteData.token },
  }), 200);

  return { slug, orgName, ownerHeaders, learnerEmail, learnerPassword, learnerHeaders };
}

async function openTenant(
  page: Page, fixture: UsageFixture, email: string, password: string,
) {
  await page.goto("/auth/sign-in");
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: /^(?:continue|lanjutkan|lanjut)$/i }).click();
  await expect(page).toHaveURL(/\/account\/workspaces$/);
  const membership = page.getByRole("article").filter({ hasText: fixture.orgName });
  await membership.getByRole("button", { name: /open workspace|buka ruang kerja/i }).click();
  await expect(page).toHaveURL(new RegExp(`/t/${fixture.slug}/`));
}

async function expectUsageScreen(page: Page, fixture: UsageFixture) {
  await page.goto(`/t/${fixture.slug}/billing/usage`);
  await expect(page.getByRole("heading", { level: 1, name: /usage/i })).toBeVisible();
  await expect(page.getByText(/usage metering/i).first()).toBeVisible();
  await expect(page.getByText(/^Resets —$/i).first()).toBeVisible();
  await expect(page.getByText(/hard limits, not silent overage/i)).toBeVisible();
  await expect(page.getByRole("button", { name: /purchase overage/i })).toBeDisabled();
  await expect(page.getByText(/no usage or metering endpoint/i).first()).toBeVisible();
  await expect(page.getByText(/add-ons/i).first()).toBeVisible();
  await expect(page.getByText(/add-on purchase needs a verified payment provider/i)
    .first()).toBeVisible();
  await expect(page.getByText(/live capacity & providers/i).first()).toBeVisible();
  await expect(page.getByText(/how usage is measured/i).first()).toBeVisible();
  await expect(page.getByText(/no quota counter is displayed rather than showing a zero/i)
    .first()).toBeVisible();
  await expect(page.getByRole("button", { name: /request add-on/i })).toHaveCount(0);
  await expect(page.getByText(/% used/)).toHaveCount(0);
}

test.describe("TN-08 tenant usage & add-ons", () => {
  test.skip(!hasCredentials(verifiedOwner), "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });

  test("owner sees honest empty usage with no metering endpoint", async ({ page, request }) => {
    const fixture = await setupFixture(request);
    const { slug, ownerHeaders, learnerHeaders } = fixture;

    for (const path of [
      `/tenants/${slug}/billing/usage`,
      `/tenants/${slug}/usage`,
      `/tenants/${slug}/metering`,
      `/tenants/${slug}/billing`,
    ]) {
      for (const headers of [ownerHeaders, learnerHeaders]) {
        expect((await request.get(`${apiBase()}${path}`, { headers })).status()).toBe(404);
      }
    }
    // The only usage read is per-module AI usage: 403 without the module.
    for (const headers of [ownerHeaders, learnerHeaders]) {
      expect((await request.get(`${apiBase()}/tenants/${slug}/ai/usage`, { headers }))
        .status()).toBe(403);
    }

    const secondAccount = requireCredentials(secondVerifiedOwner);
    const secondHeaders = await signIn(request, secondAccount.email, secondAccount.password);
    expect((await request.get(`${apiBase()}/tenants/${slug}/ai/usage`, {
      headers: secondHeaders,
    })).status()).toBe(404);
    expect((await request.get(`${apiBase()}/tenants/${slug}/usage`, {
      headers: secondHeaders,
    })).status()).toBe(404);

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    const account = requireCredentials(verifiedOwner);
    await openTenant(page, fixture, account.email, account.password);
    await expectUsageScreen(page, fixture);
    expect(pageErrors).toEqual([]);
  });

  test("learner sees the same honest empty usage", async ({ page, request }) => {
    const fixture = await setupFixture(request);

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await openTenant(page, fixture, fixture.learnerEmail, fixture.learnerPassword);
    await expectUsageScreen(page, fixture);
    expect(pageErrors).toEqual([]);
  });

  test("ID locale usage at 390px without overflow", async ({ page, request }) => {
    const fixture = await setupFixture(request);
    const account = requireCredentials(verifiedOwner);

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await page.context().addCookies([{
      name: "lms.locale", value: "id", domain: "127.0.0.1", path: "/",
    }]);
    await page.setViewportSize({ width: 390, height: 844 });
    await openTenant(page, fixture, account.email, account.password);
    await page.goto(`/t/${fixture.slug}/billing/usage`);
    await expect(page.getByRole("heading", { level: 1, name: /penggunaan/i })).toBeVisible();
    await expect(page.getByText(/beli kelebihan kuota/i).first()).toBeVisible();
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth);
    expect(overflow, `scrollWidth ${overflow} exceeds 390px viewport`).toBeLessThanOrEqual(390);
    expect(pageErrors).toEqual([]);
  });
});
