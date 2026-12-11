import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { apiBase, expectStatus, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, secondVerifiedOwner, verifiedOwner,
} from "./verified-owners";

/**
 * TN-07 live verification: tenant subscription & SaaS invoices.
 *
 * Proves against the real Go API through the real Next UI:
 * - GET /tenants/{slug}/subscription is the only subscription read: a
 *   freshly provisioned tenant returns 200 with `subscription: null`,
 *   and after a platform operator assigns an effective published plan
 *   version it returns that record (`trialing`, trial end) to members;
 * - workspace projection carries the assigned plan name to owner and
 *   learner; a non-member reads 404; a tenant owner cannot self-assign
 *   (403 "platform access denied");
 * - the billing screen shows only what the endpoint returns (plan,
 *   status, trial end) with renewal/seats/contact/currency honestly
 *   `—`, an explicit "No invoice source" empty state, no plan cards,
 *   and pay/update/download actions disabled with their reasons;
 * - ID locale renders at 390px without overflow.
 */

interface SubscriptionFixture {
  slug: string;
  orgName: string;
  planName: string;
  trialEndsAt: string;
  ownerHeaders: Record<string, string>;
  learnerEmail: string;
  learnerPassword: string;
  learnerHeaders: Record<string, string>;
}

function platformCredentials() {
  const email = process.env.PW_PLATFORM_ADMIN_EMAIL;
  const password = process.env.PW_PLATFORM_ADMIN_PASSWORD;
  if (!email || !password) {
    throw new Error("Set PW_PLATFORM_ADMIN_EMAIL and PW_PLATFORM_ADMIN_PASSWORD for the local test platform account.");
  }
  return { email, password };
}

async function setupFixture(request: APIRequestContext): Promise<SubscriptionFixture> {
  const suffix = randomUUID().slice(0, 8);
  const slug = `live-tn07-${suffix}`;
  const orgName = `Live TN07 ${suffix}`;
  const account = requireCredentials(verifiedOwner);
  const ownerHeaders = await signIn(request, account.email, account.password);

  const provisioned = await request.post(`${apiBase()}/tenants/provision`, {
    headers: ownerHeaders,
    data: { organizationName: orgName, slug, preset: "school", ownerEmail: account.email, branchName: "Main" },
  });
  expectStatus(provisioned, 201);
  const { data: { tenant } } = await provisioned.json() as {
    data: { tenant: { id: string } };
  };

  // Learner accepted by token (the by-id accept gap is recorded in TN-03).
  const learnerEmail = `tn07-learner-${suffix}@example.test`;
  const learnerPassword = `test-password-${suffix}`;
  const invite = await request.post(`${apiBase()}/tenants/${slug}/invites`, {
    headers: ownerHeaders, data: { email: learnerEmail, role: "learner" },
  });
  expectStatus(invite, 201);
  const { data: inviteData } = await invite.json() as {
    data: { invitationId: string; token: string };
  };
  expectStatus(await request.post(`${apiBase()}/auth/register`, {
    data: { email: learnerEmail, password: learnerPassword, displayName: "TN07 learner" },
  }), 201);
  const learnerHeaders = await signIn(request, learnerEmail, learnerPassword);
  expectStatus(await request.post(`${apiBase()}/tenant-invitations/accept`, {
    headers: learnerHeaders, data: { token: inviteData.token },
  }), 200);

  // Fresh tenant: no subscription record yet, for owner and learner.
  for (const headers of [ownerHeaders, learnerHeaders]) {
    const before = await request.get(`${apiBase()}/tenants/${slug}/subscription`, { headers });
    expectStatus(before, 200);
    expect(((await before.json()).data.subscription)).toBeNull();
  }

  // Platform operator assigns an effective published plan version.
  const admin = platformCredentials();
  const platformHeaders = await signIn(request, admin.email, admin.password);
  const learningModule = await request.put(`${apiBase()}/platform/modules/learning`, {
    headers: platformHeaders,
    data: {
      name: "Learning", category: "learning", description: "Learning test fixture",
      core: true, status: "enabled", dependencies: [],
    },
  });
  expect([200, 409]).toContain(learningModule.status());

  const planName = `TN07 Plan ${suffix}`;
  const effectiveAt = new Date(Date.now() - 10_000);
  const plan = await request.post(`${apiBase()}/platform/plans`, {
    headers: platformHeaders,
    data: {
      planKey: `tn07-${suffix}`, planName, currency: "IDR",
      priceMonthMinor: 15_000_000, trialDays: 14,
      effectiveAt: effectiveAt.toISOString(), modules: ["learning"],
    },
  });
  expectStatus(plan, 201);
  const { data: { plan: planVersion } } = await plan.json() as {
    data: { plan: { id: string } };
  };
  expectStatus(await request.post(`${apiBase()}/platform/plans/${planVersion.id}/publish`, {
    headers: platformHeaders, data: {},
  }), 200);
  const assigned = await request.post(`${apiBase()}/platform/tenants/${tenant.id}/subscription`, {
    headers: platformHeaders, data: { planVersionId: planVersion.id },
  });
  expectStatus(assigned, 200);
  const { data: { subscription } } = await assigned.json() as {
    data: { subscription: { status: string; trialEndsAt: string; planVersionId: string } };
  };
  expect(subscription.status).toBe("trialing");
  expect(subscription.planVersionId).toBe(planVersion.id);

  // The tenant owner cannot self-assign a plan.
  const selfAssign = await request.post(`${apiBase()}/platform/tenants/${tenant.id}/subscription`, {
    headers: ownerHeaders, data: { planVersionId: planVersion.id },
  });
  expectStatus(selfAssign, 403);

  return {
    slug, orgName, planName,
    trialEndsAt: subscription.trialEndsAt,
    ownerHeaders, learnerEmail, learnerPassword, learnerHeaders,
  };
}

async function openTenant(
  page: Page, fixture: SubscriptionFixture, email: string, password: string,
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

async function expectBillingScreen(page: Page, fixture: SubscriptionFixture) {
  await page.goto(`/t/${fixture.slug}/billing`);
  await expect(page.getByRole("heading", { level: 1, name: /subscription|saaS/i })).toBeVisible();
  await expect(page.getByText(/^trialing$/i).first()).toBeVisible();
  await expect(page.getByText(fixture.planName).first()).toBeVisible();
  await expect(page.getByText(/trial ends/i).first()).toBeVisible();
  await expect(page.getByText(fixture.trialEndsAt.slice(0, 10)).first()).toBeVisible();
  await expect(page.getByText(/no invoice source/i).first()).toBeVisible();
  await expect(page.getByText(/0 records/).first()).toBeVisible();
  await expect(page.getByText(/renewal date, seats, contact and currency are not exposed/i)
    .first()).toBeVisible();
  await expect(page.getByRole("button", { name: /pay outstanding invoice/i })).toBeDisabled();
  await expect(page.getByRole("button", { name: /update payment method/i })).toBeDisabled();
  await expect(page.getByRole("button", { name: /download latest invoice/i })).toBeDisabled();
  await expect(page.getByRole("button", { name: /preview change/i })).toHaveCount(0);
}

test.describe("TN-07 tenant subscription", () => {
  test.skip(!hasCredentials(verifiedOwner), "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });

  test("owner sees the assigned trialing subscription with honest empty invoices", async ({
    page, request,
  }) => {
    const fixture = await setupFixture(request);
    const { slug, ownerHeaders, learnerHeaders } = fixture;

    for (const headers of [ownerHeaders, learnerHeaders]) {
      const resp = await request.get(`${apiBase()}/tenants/${slug}/subscription`, { headers });
      expectStatus(resp, 200);
      const sub = ((await resp.json()).data.subscription) as {
        status: string; trialEndsAt: string;
      };
      expect(sub.status).toBe("trialing");
      expect(sub.trialEndsAt).toBe(fixture.trialEndsAt);
    }

    const secondAccount = requireCredentials(secondVerifiedOwner);
    const secondHeaders = await signIn(request, secondAccount.email, secondAccount.password);
    expect((await request.get(`${apiBase()}/tenants/${slug}/subscription`, {
      headers: secondHeaders,
    })).status()).toBe(404);

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    const account = requireCredentials(verifiedOwner);
    await openTenant(page, fixture, account.email, account.password);
    await expectBillingScreen(page, fixture);
    expect(pageErrors).toEqual([]);
  });

  test("learner sees the same subscription read-only", async ({ page, request }) => {
    const fixture = await setupFixture(request);

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await openTenant(page, fixture, fixture.learnerEmail, fixture.learnerPassword);
    await expectBillingScreen(page, fixture);
    expect(pageErrors).toEqual([]);
  });

  test("ID locale subscription at 390px without overflow", async ({ page, request }) => {
    const fixture = await setupFixture(request);
    const account = requireCredentials(verifiedOwner);

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await page.context().addCookies([{
      name: "lms.locale", value: "id", domain: "127.0.0.1", path: "/",
    }]);
    await page.setViewportSize({ width: 390, height: 844 });
    await openTenant(page, fixture, account.email, account.password);
    await page.goto(`/t/${fixture.slug}/billing`);
    await expect(page.getByRole("heading", { level: 1, name: /langganan/i })).toBeVisible();
    await expect(page.getByText(new RegExp(fixture.planName.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")))
      .last()).toBeVisible();
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth);
    expect(overflow, `scrollWidth ${overflow} exceeds 390px viewport`).toBeLessThanOrEqual(390);
    expect(pageErrors).toEqual([]);
  });
});
